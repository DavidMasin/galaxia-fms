package main

import (
	"crypto/ed25519"
	"encoding/json"
	"github.com/DavidMasin/galaxia-fms/fieldctl"
	"github.com/DavidMasin/galaxia-fms/guard"
	"github.com/DavidMasin/galaxia-fms/join"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

const (
	laptopAt = "10.0.100.30:5000"
	here     = "127.0.0.1:5000"
)

func asksToJoin(t *testing.T, handler http.Handler, key ed25519.PrivateKey, name string) join.Answer {
	var answer join.Answer
	hello := join.Hello{Name: name, Mac: "8c:16:45:00:00:14", Key: key.Public().(ed25519.PublicKey)}
	for i := 0; i < 2 && answer.State == ""; i++ {
		hello.Count, hello.Session, hello.Nonce = answer.Count+1, answer.Session, guard.NewNonce()
		body, _ := json.Marshal(join.SignHello(key, hello))
		code, back := send(handler, nil, "POST", join.Path, string(body), laptopAt, fieldAddress)
		require.Equal(t, http.StatusOK, code, back)
		var signed guard.Signed
		require.NoError(t, json.Unmarshal([]byte(back), &signed))
		var err error
		answer, err = join.OpenAnswer(signed, hello)
		require.NoError(t, err)
	}
	return answer
}

func TestJoiningThroughTheFieldApp(t *testing.T) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "galaxia-join.exe"), []byte("a program"), 0o600))
	s := testServer(t)
	require.NoError(t, os.WriteFile(filepath.Join(folder, "galaxia-join-darwin-arm64"), []byte("for a Mac"), 0o600))
	s.join = loadJoinPrograms(folder)
	s.controller.SetJoinPrograms(s.join.list())
	s.profile.RobotRadio.TeamNumber = 5987
	handler := s.routes()
	_, key, _ := ed25519.GenerateKey(nil)
	name := `<img src=x onerror=alert(1)>`
	assert.Equal(t, join.Asking, asksToJoin(t, handler, key, name).State)

	// The page and the program are open to everybody on the network, and name nobody.
	code, page := send(handler, nil, "GET", join.PagePath, "", laptopAt, fieldAddress)
	assert.Equal(t, http.StatusOK, code)
	// A false page would have the false file's sum, so the sum is on the field computer's own screen only.
	assert.NotContains(t, page, s.join.file("galaxia-join.exe").Sum)
	assert.Contains(t, page, "the field computer's own screen")
	assert.Contains(t, page, "$(uname -s)-$(uname -m)")
	assert.Contains(t, page, "Run anyway")
	assert.NotContains(t, page, "onerror")
	code, program := send(handler, nil, "GET", join.ProgramPath, "", laptopAt, fieldAddress)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "a program", program)

	for path, want := range map[string]string{"Darwin-arm64": "for a Mac", "Linux-x86_64": "", "..%2fgalaxia-join.exe": "",
		"SunOS-sparc": ""} {
		code, got := send(handler, nil, "GET", join.GetPath+path, "", laptopAt, fieldAddress)
		if want == "" {
			assert.Equal(t, http.StatusNotFound, code, path)
		} else {
			assert.Equal(t, want, got, path)
		}
	}
	code, sign := send(handler, nil, "GET", "/join/sign", "", laptopAt, fieldAddress)
	assert.Equal(t, http.StatusOK, code)
	assert.Contains(t, sign, `data-page="http://10.0.100.5:8770/join"`)
	assert.NotContains(t, sign, "onerror")
	code, start := send(handler, nil, "GET", "/api/join", "", laptopAt, fieldAddress)
	assert.Equal(t, http.StatusOK, code)
	assert.NotContains(t, start, "onerror")

	// Who is here, and the yes, are only for this computer.
	id := guard.KeyId(key.Public().(ed25519.PublicKey))
	for _, request := range [][2]string{{"GET", "/api/robot-computers"}, {"POST", "/api/robot-computers/" + id}} {
		code, _ = send(handler, nil, request[0], request[1], `{"letIn":true}`, laptopAt, fieldAddress)
		assert.Equal(t, http.StatusForbidden, code, request)
	}
	code, body := send(handler, nil, "GET", "/api/robot-computers", "", here, "localhost:8770")
	require.Equal(t, http.StatusOK, code)
	var view fieldctl.RobotComputers
	require.NoError(t, json.Unmarshal([]byte(body), &view))
	require.Len(t, view.Waiting, 1)
	assert.Equal(t, s.join.file("galaxia-join.exe").Sum, view.Sum)
	assert.NotEmpty(t, view.Free)

	answer := func(body any) (int, string) {
		data, _ := json.Marshal(body)
		return send(handler, nil, "POST", "/api/robot-computers/"+id, string(data), here, "localhost:8770")
	}
	code, body = answer(map[string]any{"letIn": true, "wants": view.Waiting[0].Wants})
	assert.Equal(t, http.StatusUnprocessableEntity, code)
	assert.Contains(t, body, "code")
	// The old way in, as Galaxia 1.2.0 asks for it, lets nobody in to the robot.
	code, _ = send(handler, nil, "PUT", "/api/access/asking/"+id, `{"letIn":true}`, here, "localhost:8770")
	assert.Equal(t, http.StatusUnprocessableEntity, code)
	code, body = send(handler, nil, "GET", "/api/access/overview", "", here, "localhost:8770")
	assert.Equal(t, http.StatusOK, code)
	assert.NotContains(t, body, id)

	code, body = answer(fieldctl.ComputerAnswer{LetIn: true, Code: view.Waiting[0].Code, Wants: view.Waiting[0].Wants})
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, join.In, asksToJoin(t, handler, key, name).State)
	code, _ = answer(map[string]any{})
	assert.Equal(t, http.StatusUnprocessableEntity, code)
	code, body = answer(map[string]any{"confirm": true})
	require.Equal(t, http.StatusOK, code, body)
	assert.Equal(t, join.Out, asksToJoin(t, handler, key, name).State)

	// Without the program beside the app the page says so.
	s.join = nil
	_, page = send(handler, nil, "GET", join.PagePath, "", laptopAt, fieldAddress)
	assert.Contains(t, page, "does not have the program")
	code, _ = send(handler, nil, "GET", join.ProgramPath, "", laptopAt, fieldAddress)
	assert.Equal(t, http.StatusNotFound, code)
}
