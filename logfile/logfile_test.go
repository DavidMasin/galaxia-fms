package logfile

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

// robotLog writes a log as WPILib does.
type robotLog struct {
	bytes.Buffer
	ids map[string]uint32
}

func newLog(about string) *robotLog {
	log := &robotLog{ids: map[string]uint32{}}
	log.WriteString("WPILOG\x00\x01")
	log.text(about)
	return log
}

func (log *robotLog) text(text string) {
	_ = binary.Write(log, binary.LittleEndian, uint32(len(text)))
	log.WriteString(text)
}

func (log *robotLog) record(id uint32, atUs int64, payload []byte) {
	log.WriteByte(3 | 3<<2 | 7<<4)
	_ = binary.Write(log, binary.LittleEndian, []uint32{id, uint32(len(payload))})
	_ = binary.Write(log, binary.LittleEndian, atUs)
	log.Write(payload)
}

func (log *robotLog) set(name, kind string, at float64, value any) {
	atUs := int64(math.Round(at * 1e6))
	id, known := log.ids[name]
	if !known {
		id = uint32(len(log.ids) + 1)
		log.ids[name] = id
		start := &robotLog{}
		_ = binary.Write(start, binary.LittleEndian, struct {
			Kind uint8
			Id   uint32
		}{0, id})
		start.text(name)
		start.text(kind)
		start.text("")
		log.record(0, atUs, start.Bytes())
	}
	var payload bytes.Buffer
	if text, ok := value.(string); ok {
		payload.WriteString(text)
	} else {
		_ = binary.Write(&payload, binary.LittleEndian, value)
	}
	log.record(id, atUs, payload.Bytes())
}

// enable writes what WPILib's own Driver Station log has: autonomous, a short break, and driving.
func (log *robotLog) enable(at, seconds float64) {
	log.set("DS:enabled", "boolean", at, true)
	log.set("DS:autonomous", "boolean", at+0.00001, true)
	log.set("DS:enabled", "boolean", at+seconds/3, false)
	log.set("DS:autonomous", "boolean", at+seconds/3+0.01, false)
	log.set("DS:enabled", "boolean", at+seconds/3+0.5, true)
	log.set("DS:enabled", "boolean", at+seconds, false)
}

func look(t *testing.T, log *robotLog, name string) *Log {
	found, err := Look(bytes.NewReader(log.Bytes()), name)
	require.NoError(t, err)
	return found
}

var evening = time.Date(2027, 1, 5, 17, 0, 0, 0, time.UTC)

func TestLookAtALog(t *testing.T) {
	log := newLog("")
	log.set("/.schema/struct:Aim", "structschema", 0, "double far; Rotation2d turn; enum {no=0, yes=1} int8 state; float gains[2]; bool ready:1; int8 slot:3")
	log.set("NT:/.schema/struct:Rotation2d", "structschema", 0, "double value")
	log.set("systemTime", "int64", 2, int64(1000)) // Nobody has set it yet.
	log.set("DS:enabled", "boolean", 3, false)
	log.set("/Robot/Arm/Angle", "double", 5, 4.5)
	log.set("NT:/Robot/Arm/Angle", "double", 5.1, 4.5)
	log.set("NT:/FMSInfo/FMSControlWord", "int64", 5.2, int64(1))
	log.set("/Robot/Aim", "struct:Aim", 6, append(append(binary.LittleEndian.AppendUint64(nil, math.Float64bits(2.5)),
		binary.LittleEndian.AppendUint64(nil, math.Float64bits(1))...), 0xff, 0, 0, 0x80, 0x3f, 0, 0, 0, 0x40, 0b1101))
	log.set("/Robot/Odd", "struct:NotTold", 6, int64(1))
	log.set("/Robot/Pose", "struct:Pose2d", 6, []float64{1, 2, math.Pi})
	log.set("/Robot/Text", "string", 6, "words")
	log.set("systemTime", "int64", 10, evening.UnixMicro())
	log.enable(20, 30)
	log.enable(53, 6) // So soon that it is the same film.
	log.enable(100, 9)
	found := look(t, log, "WPILIB_20200101_000000.wpilog")

	assert.Equal(t, ClockRobot, found.Clock)
	assert.Equal(t, evening.Add(-5*time.Second).UTC(), found.Wall(5e6).UTC())
	require.Len(t, found.Enables, 2)
	assert.Equal(t, 39.0, found.Enables[0].Seconds())
	assert.Equal(t, []Mode{{"auto", 20e6}, {"disabled", 30e6}, {"teleop", 30.5e6}, {"disabled", 50e6},
		{"auto", 53e6}, {"disabled", 55e6}, {"teleop", 55.5e6}, {"disabled", 59e6}}, found.Enables[0].Modes)
	assert.Equal(t, []string{"struct:NotTold"}, found.Unread)
	assert.False(t, found.Damaged)
	names := map[string]string{}
	for _, name := range found.Names {
		names[name.Name] = name.Kind
	}
	assert.Equal(t, "number", names["/Robot/Pose#degrees"])
	assert.Equal(t, "flag", names["/Robot/Aim#ready"])
	assert.NotContains(t, names, "/Robot/Text")

	series, err := found.Read(bytes.NewReader(log.Bytes()), 15e6, 60e6)
	require.NoError(t, err)
	for name, value := range map[string]float64{"/Robot/Arm/Angle": 4.5, "/Robot/Aim#far": 2.5, "/Robot/Aim#turn.value": 1,
		"/Robot/Aim#state": -1, "/Robot/Aim#gains.1": 2, "/Robot/Aim#ready": 1, "/Robot/Aim#slot": -2,
		"/Robot/Pose#degrees": 180} {
		require.Contains(t, series, name)
		assert.Equal(t, []float64{0}, series[name].Times, name) // It held already when the stretch began.
		assert.InDelta(t, value, series[name].Values[0], 1e-9, name)
	}
	assert.Equal(t, []float64{0, 5, 15, 15.5, 35, 38, 40, 40.5, 44}, series["DS:enabled"].Times)

	_, err = found.Read(strings.NewReader("PK"), 0, 1)
	assert.ErrorIs(t, err, ErrNotALog)
	other := newLog("")
	other.set("/Else", "double", 1, 1.0)
	_, err = found.Read(bytes.NewReader(other.Bytes()), 0, 5e6)
	assert.ErrorIs(t, err, ErrOtherFile)
}

func TestControlWordsAndLibraries(t *testing.T) {
	for name, set := range map[string]func(log *robotLog, at float64, on bool){
		"2026": func(log *robotLog, at float64, on bool) {
			word := int64(0b100000)
			if on {
				word |= 0b11
			}
			log.set("NT:/FMSInfo/FMSControlWord", "int64", at, word)
		},
		"2027": func(log *robotLog, at float64, on bool) {
			word := uint64(1) << 56
			if on {
				word |= 1 << 58
			}
			log.set("NT:/DriverStation/ControlWord", "struct:ControlWord", at, word)
		},
		"AdvantageKit": func(log *robotLog, at float64, on bool) {
			log.set("/DriverStation/Enabled", "boolean", at, on)
			log.set("/DriverStation/Autonomous", "boolean", at, on)
		},
	} {
		log := newLog("")
		set(log, 1, false)
		set(log, 10, true)
		set(log, 25, false)
		set(log, 60, true)
		log.set("/x", "double", 70, 1.0) // The robot lost its power while enabled.
		found := look(t, log, "")
		require.Len(t, found.Enables, 2, name)
		assert.Equal(t, 15.0, found.Enables[0].Seconds(), name)
		assert.Equal(t, "auto", found.Enables[0].Modes[0].Mode, name)
		assert.Equal(t, 10.0, found.Enables[1].Seconds(), name)
		assert.Equal(t, ClockNone, found.Clock, name)
	}
}

func TestFilesThatAreBroken(t *testing.T) {
	for _, text := range []string{"", "WPILOG", "PK\x03\x04 something else", "WPILOG\x00\x01\xff\xff\xff\xff"} {
		_, err := Look(strings.NewReader(text), "")
		assert.ErrorIs(t, err, ErrNotALog)
	}
	log := newLog("")
	log.enable(10, 9)
	whole := log.Bytes()
	for cut := range len(whole) - 12 { // Cut off anywhere, as after a power cut.
		_, err := Look(bytes.NewReader(whole[:12+cut]), "")
		assert.NoError(t, err)
	}
	damaged := append(slices.Clone(whole), bytes.Repeat([]byte{0xff}, 40)...)
	found, err := Look(bytes.NewReader(damaged), "")
	require.NoError(t, err)
	assert.True(t, found.Damaged)
	assert.Len(t, found.Enables, 1)
}

func FuzzLook(f *testing.F) {
	log := newLog("")
	log.set("/.schema/struct:A", "structschema", 0, "double far; int8 x:3; B b[2]")
	log.set("/.schema/struct:B", "structschema", 0, "uint16 y;bool z")
	log.set("/a", "struct:A[]", 1, make([]byte, 60))
	log.enable(10, 9)
	f.Add(log.Bytes())
	f.Fuzz(func(t *testing.T, data []byte) {
		if found, err := Look(bytes.NewReader(data), ""); err == nil {
			Match(found, []Film{{"a", evening, 30, []Span{{3, 12}}}})
			_, _ = found.Read(bytes.NewReader(data), found.FirstUs, found.LastUs)
		}
	})
}

func TestThinKeepsWhatAValueReached(t *testing.T) {
	one := &Series{Kind: "number"}
	for i := range 100_000 {
		value := math.Sin(float64(i) / 50)
		if i == 70_123 {
			value = 99
		}
		one.add(float64(i)/100, value, 400)
	}
	assert.LessOrEqual(t, len(one.Times), 800)
	assert.Contains(t, one.Values, 99.0)
	assert.True(t, slices.IsSorted(one.Times))
	assert.Greater(t, one.Times[len(one.Times)-1], 990.0)
}

func TestSchemaThatCannotBeRead(t *testing.T) {
	for _, schema := range []string{"", "double", "Other x", "A again", "double x[-1]", "float x:3", "enum {a=1 int8 x"} {
		_, ok := layoutOf(map[string]string{"A": schema}, "A", 0)
		assert.False(t, ok, schema)
	}
}

// filmed is an evening of films of enables that begin at some seconds and last some.
func filmed(enables [][2]float64) []Film {
	films := []Film{}
	for i, enable := range enables {
		start := evening.Add(time.Duration((enable[0] - 3) * float64(time.Second)))
		films = append(films, Film{fmt.Sprint(i), start, enable[1] + 8, []Span{{3.3, 3.4 + enable[1]}}})
	}
	return films
}

func TestMatch(t *testing.T) {
	enables := [][2]float64{{100, 12}, {200, 31}, {300, 12.4}, {420, 7}, {500, 65}, {700, 18}}
	films := filmed(enables)
	// The robot was started 50 seconds into the evening, and missed the first film's battery change.
	log := func(clock float64) *robotLog {
		log := newLog("")
		if clock >= 0 {
			log.set("systemTime", "int64", 1, evening.Add(time.Duration((51+clock)*1e9)).UnixMicro())
		}
		for _, enable := range enables[1:] {
			log.enable(enable[0]-50, enable[1])
		}
		return log
	}
	check := func(name string, found *Log, sure Sure) {
		places := Match(found, films)
		require.Len(t, places, 5, name)
		for i, place := range places {
			assert.Equal(t, fmt.Sprint(i+1), place.Film, name)
			assert.InDelta(t, 3.3, place.StartsAt, 0.01, name)
			assert.Equal(t, sure, place.Sure, name)
		}
	}
	check("the clock is right", look(t, log(0), ""), Yes)
	check("it is 40 seconds ahead", look(t, log(40), ""), Yes)
	check("it is three days ahead", look(t, log(3*86400), ""), Yes)
	check("there is none", look(t, log(-1), ""), Yes)

	single := newLog("")
	single.enable(5, 31)
	places := Match(look(t, single, ""), films)
	assert.Equal(t, Place{"1", 3.3, Guess, roughly / 2}, places[0], "only its length says so")
	single = newLog("")
	single.enable(5, 12.2)
	assert.Equal(t, NoFilm, Match(look(t, single, ""), films)[0].Sure, "two films are as long")
	single.set("systemTime", "int64", 30, evening.Add(325*time.Second).UnixMicro())
	assert.Equal(t, Place{"2", 3.3, Yes, roughly / 2}, Match(look(t, single, ""), films)[0])

	// A film that was made by hand has no enables of its own.
	byHand := []Film{{"hand", evening, 600, nil}}
	places = Match(look(t, log(0), ""), byHand)
	assert.Equal(t, Place{"hand", 200, Guess, clockAlone}, places[0])
	assert.Equal(t, NoFilm, places[4].Sure, "it was over by then")

	refined := places[0].Refine(Enable{StartUs: 0, EndUs: 31e6}, []Span{{100, 131}, {202, 233.1}})
	assert.Equal(t, Place{"hand", 202, Likely, 0.1}, refined)
	assert.Equal(t, []Span{{1, 9}, {20, 30}}, Join([]Span{{20, 30}, {1, 4}, {6, 9}, {7, 8}}))
}

// Many films, some as long as others by chance: nothing may be called sure that is wrong.
func TestMatchAmongManyFilms(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	wrong := 0
	for range 60 {
		enables, at := [][2]float64{}, 0.0
		for range 800 {
			at += 20 + random.Float64()*3000
			length := 4 + random.Float64()*30
			enables = append(enables, [2]float64{at, length})
			at += length
		}
		log := newLog("")
		for i := range 3 {
			log.enable(float64(10+100*i)+random.Float64()*50, 4+random.Float64()*30) // Films of these were never made.
		}
		for _, place := range Match(look(t, log, ""), filmed(enables)) {
			if place.Sure == Yes {
				wrong++
			}
		}
	}
	assert.Zero(t, wrong)
}

// Odd files must cost no more than ordinary ones, and give what can be had of them.
func TestLogsThatAreOdd(t *testing.T) {
	log := newLog("")
	for i := 200; i > 0; i-- { // Time that runs backwards.
		log.set("/x", "double", float64(i), float64(i))
		log.set("DS:enabled", "boolean", float64(i), i%2 == 0)
	}
	found := look(t, log, "")
	_ = Match(found, filmed([][2]float64{{100, 1}, {200, 1}}))
	for _, enable := range found.Enables {
		assert.LessOrEqual(t, enable.StartUs, enable.EndUs)
	}
	_, err := found.Read(bytes.NewReader(log.Bytes()), found.FirstUs, found.LastUs)
	assert.NoError(t, err)

	log = newLog("")
	enables := [][2]float64{}
	for i := range 5000 {
		length := 2 + float64(i*i*7919%10007)/500
		enables = append(enables, [2]float64{float64(i * 40), length})
		log.set("DS:enabled", "boolean", float64(i*40+1), true)
		log.set("DS:enabled", "boolean", float64(i*40+1)+length, false)
	}
	begun := time.Now()
	places := Match(look(t, log, ""), filmed(enables[2000:3000]))
	require.Len(t, places, 5000)
	assert.Equal(t, Yes, places[2500].Sure)
	assert.Equal(t, "500", places[2500].Film)
	assert.Equal(t, NoFilm, places[100].Sure)
	assert.Less(t, time.Since(begun), 20*time.Second)

	again := newLog("")
	for i := range 5 {
		again.enable(float64(100*i), float64(9+i))
	}
	twice := append(filmed([][2]float64{{100, 9}, {200, 10}, {300, 11}, {400, 12}, {500, 13}}),
		filmed([][2]float64{{9100, 9}, {9200, 10}, {9300, 11}, {9400, 12}, {9500, 13}})...)
	assert.Equal(t, NoFilm, Match(look(t, again, ""), twice)[0].Sure, "two evenings fit equally well")

	const never = float64(1 << 42) // Seconds: 140,000 years.
	log = newLog("")
	log.set("DS:enabled", "boolean", 1, false)
	log.set("DS:enabled", "boolean", 20, true)
	log.set("/x", "double", never, 7.0)
	log.set("/x", "double", -5, 8.0)
	log.set("/x", "double", 21, 9.0)
	log.set("DS:enabled", "boolean", 30, false)
	log.set("DS:enabled", "boolean", never, true)
	found = look(t, log, "")
	assert.True(t, found.Damaged)
	require.Len(t, found.Enables, 1)
	assert.Equal(t, 10.0, found.Enables[0].Seconds())
	assert.Equal(t, int64(30e6), found.LastUs)
	series, err := found.Read(bytes.NewReader(log.Bytes()), 20e6, 25e6)
	require.NoError(t, err)
	assert.Equal(t, []float64{9}, series["/x"].Values)

	log = newLog("") // The first time is the wrong one.
	log.set("DS:enabled", "boolean", never, true)
	for i := range 300 {
		log.set("/x", "double", float64(i+1), float64(i))
	}
	log.enable(400, 10)
	found = look(t, log, "")
	require.Len(t, found.Enables, 1)
	assert.Equal(t, 10.0, found.Enables[0].Seconds())
	assert.Less(t, found.LastUs, int64(1000e6))

	log = newLog("")
	log.set("/x", "double", 1, 1.0)
	log.Write([]byte{0x7f, 1, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 1, 0, 0, 0, 0, 0, 0, 0}) // It says it has 4 GB.
	assert.True(t, look(t, log, "").Damaged)
}
