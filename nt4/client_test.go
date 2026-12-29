package nt4

import (
	"context"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func TestPublishedValueReachesASubscriber(t *testing.T) {
	server := NewTestServer(t)
	ctx := context.Background()

	reader, err := Dial(ctx, server.Address(), "reader")
	require.NoError(t, err)
	defer reader.Close()
	received := make(chan Value, 10)
	require.NoError(t, reader.Subscribe([]string{"/sys/"}, true, func(value Value) { received <- value }))

	writer, err := Dial(ctx, server.Address(), "writer")
	require.NoError(t, err)
	defer writer.Close()
	assert.Equal(t, "/nt/writer", server.path)
	assert.Equal(t, "v4.1.networktables.first.wpi.edu", server.subprotocol)
	battery, err := writer.Publish("/sys/battery", "double")
	require.NoError(t, err)
	// The subscriber has to hear of the topic before its values mean anything to it.
	require.Eventually(t, func() bool {
		reader.lock.Lock()
		defer reader.lock.Unlock()
		return len(reader.topics) == 1
	}, time.Second, 5*time.Millisecond)
	require.NoError(t, battery.Set(12.5))

	select {
	case value := <-received:
		assert.Equal(t, "/sys/battery", value.Topic)
		assert.Equal(t, "double", value.Type)
		assert.Equal(t, 12.5, value.Value)
		// Values carry the server's clock, not this computer's.
		assert.InDelta(t, testServerTimeUs, value.TimestampUs, 2_000_000)
	case <-time.After(2 * time.Second):
		t.Fatal("the value never arrived")
	}
	assert.Equal(t, 12.5, server.Value("/sys/battery"))

	// A robot ignores a value older than the one it has.
	now := time.Now()
	require.NoError(t, battery.SetAt(12.0, now))
	require.NoError(t, battery.SetAt(11.5, now.Add(-time.Second)))
	first, second := <-received, <-received
	assert.Equal(t, 11.5, second.Value)
	assert.Greater(t, second.TimestampUs, first.TimestampUs)
}

func TestDialFailsWithoutAServer(t *testing.T) {
	server := NewTestServer(t)
	address := server.Address()
	server.Close()
	_, err := Dial(context.Background(), address, "nobody")
	assert.Error(t, err)
}

func TestDoneClosesWhenTheServerGoesAway(t *testing.T) {
	server := NewTestServer(t)
	client, err := Dial(context.Background(), server.Address(), "client")
	require.NoError(t, err)
	server.lock.Lock()
	for connected := range server.clients {
		connected.conn.Close()
	}
	server.lock.Unlock()
	select {
	case <-client.Done():
		assert.Error(t, client.Err())
	case <-time.After(2 * time.Second):
		t.Fatal("the client did not notice")
	}
}

func TestPublishRefusesAnUnknownType(t *testing.T) {
	server := NewTestServer(t)
	client, err := Dial(context.Background(), server.Address(), "client")
	require.NoError(t, err)
	defer client.Close()
	_, err = client.Publish("/x", "elephant")
	assert.Error(t, err)
}

func TestMessagePackRoundTrip(t *testing.T) {
	values := []any{nil, true, false, int64(0), int64(127), int64(128), int64(-1), int64(-32), int64(-33),
		int64(70000), int64(-70000), int64(1) << 40, -(int64(1) << 40), 12.75, "battery", strings.Repeat("x", 300),
		[]byte{1, 2, 3}, make([]byte, 300), []any{int64(1), "two", 3.0}}
	for _, value := range values {
		data, err := appendValue(nil, value)
		require.NoError(t, err)
		decoded, rest, err := decodeValue(data)
		require.NoError(t, err)
		assert.Empty(t, rest)
		assert.Equal(t, value, decoded)
	}
	_, err := appendValue(nil, struct{}{})
	assert.Error(t, err)
}

func TestMessagePackReadsWhatNtcoreSends(t *testing.T) {
	// A double update as in the specification: topic 1, two minutes, type 1, value 0.5 as a float.
	value, rest, err := decodeValue([]byte{0x94, 0x01, 0xd2, 0x07, 0x27, 0x0e, 0x00, 0x01, 0xca, 0x3f, 0x00, 0x00, 0x00})
	require.NoError(t, err)
	assert.Empty(t, rest)
	assert.Equal(t, []any{int64(1), int64(120_000_000), int64(1), 0.5}, value)

	// A list of publishers: [{"client": "a@1", "pubuid": 3}].
	publishers := DecodeMessagePack([]byte{0x91, 0x82, 0xa6, 'c', 'l', 'i', 'e', 'n', 't', 0xa3, 'a', '@', '1',
		0xa6, 'p', 'u', 'b', 'u', 'i', 'd', 0x03})
	assert.Equal(t, []any{map[string]any{"client": "a@1", "pubuid": int64(3)}}, publishers)

	// Data that ends early is an error, not a crash.
	for _, short := range [][]byte{{}, {0x94, 0x01}, {0xcb, 0x01}, {0xa5, 'a'}, {0xc4, 0x05, 1}, {0xdc, 0x00}} {
		_, _, err := decodeValue(short)
		assert.Error(t, err)
	}
	assert.Nil(t, DecodeMessagePack([]byte{0xc1}))
}

func TestRoundTripsAreTakenOnce(t *testing.T) {
	server := NewTestServer(t)
	client, err := Dial(context.Background(), server.Address(), "reader")
	require.NoError(t, err)
	defer client.Close()
	client.TakeRoundTrips()
	require.NoError(t, client.AskTime())
	var trips []time.Duration
	require.Eventually(t, func() bool {
		trips = client.TakeRoundTrips()
		return len(trips) > 0
	}, time.Second, time.Millisecond)
	assert.GreaterOrEqual(t, trips[0], time.Duration(0))
	assert.Less(t, trips[0], time.Second)
	assert.Empty(t, client.TakeRoundTrips())
}
