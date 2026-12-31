package update

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVersions(t *testing.T) {
	for _, version := range []string{"1.2.0", "0.0.1", "10.20.30"} {
		assert.True(t, ValidVersion(version), version)
	}
	for _, version := range []string{"", "1.2", "v1.2.0", "1.2.0-beta", "../1.2.0", "1.2.0/..", "1.2.0\n", "99999.0.0"} {
		assert.False(t, ValidVersion(version), version)
	}
	assert.Negative(t, Compare("1.9.0", "1.10.0"))
	assert.Positive(t, Compare("2.0.0", "1.99.99"))
	assert.Zero(t, Compare("1.2.3", "1.2.3"))
}

func TestSafePath(t *testing.T) {
	for _, name := range []string{"galaxia-fms.exe", "static/js/lib/a b.js", ".hidden"} {
		assert.True(t, safePath(name), name)
	}
	for _, name := range []string{"", "/a", "../a", "a/../../b", "a//b", "a/", `a\b`, `..\a`, "C:a", "a:stream", "a/.", "a.",
		"a /b", "a\x00"} {
		assert.False(t, safePath(name), name)
	}
}

// packageOf makes a package with the files, and lets a test change it before it is closed.
func packageOf(t *testing.T, kind Kind, version string, files map[string]string) []byte {
	folder := t.TempDir()
	for name, content := range files {
		path := filepath.Join(folder, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
	}
	var out bytes.Buffer
	require.NoError(t, MakePackage(folder, kind, version, &out))
	return out.Bytes()
}

func open(t *testing.T, data []byte) *zip.Reader {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	require.NoError(t, err)
	return archive
}

// installed is an installation with one version.
func installed(t *testing.T, version string) *Installation {
	installation := New(filepath.Join(t.TempDir(), "programs"), t.TempDir(), FieldPc)
	_, err := installation.Stage(t.Context(), open(t, packageOf(t, FieldPc, version, map[string]string{"a.txt": version})))
	require.NoError(t, err)
	installation.Current = version
	require.NoError(t, installation.Save())
	return installation
}

func versions(t *testing.T, installation *Installation) string {
	entries, err := os.ReadDir(filepath.Join(installation.root, versionsFolder))
	require.NoError(t, err)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return strings.Join(names, " ")
}

func TestStage(t *testing.T) {
	installation := installed(t, "1.0.0")
	files := map[string]string{"galaxia-fms": "program", "static/js/a.js": "script"}
	version, err := installation.Stage(t.Context(), open(t, packageOf(t, FieldPc, "1.1.0", files)))
	assert.NoError(t, err)
	assert.Equal(t, "1.1.0", version)
	assert.NoError(t, installation.Verify("1.1.0"))
	assert.Equal(t, "1.0.0", installation.Current, "it is only there, not in use")

	// A file that changed is noticed, and a new try puts the version right.
	path := filepath.Join(installation.VersionFolder("1.1.0"), "static", "js", "a.js")
	assert.NoError(t, os.WriteFile(path, []byte("other"), 0o644))
	assert.ErrorContains(t, installation.Verify("1.1.0"), "static/js/a.js has changed")
	_, err = installation.Stage(t.Context(), open(t, packageOf(t, FieldPc, "1.1.0", files)))
	assert.NoError(t, err)
	assert.NoError(t, installation.Verify("1.1.0"))
	assert.NoError(t, os.Remove(path))
	assert.ErrorContains(t, installation.Verify("1.1.0"), "lacks static/js/a.js")

	_, err = installation.Stage(t.Context(), open(t, packageOf(t, DriverStationPc, "1.2.0", files)))
	assert.ErrorContains(t, err, "driver station computer")
	assert.Equal(t, "1.0.0 1.1.0", versions(t, installation))
}

func TestStageRefuses(t *testing.T) {
	write := func(list map[string]string, entries ...string) []byte {
		var out bytes.Buffer
		archive := zip.NewWriter(&out)
		for _, name := range entries {
			writer, _ := archive.Create(name)
			_, _ = writer.Write([]byte("content"))
		}
		writer, _ := archive.Create(releaseFile)
		_ = json.NewEncoder(writer).Encode(Release{Version: "1.1.0", Kind: FieldPc, Files: list})
		require.NoError(t, archive.Close())
		return out.Bytes()
	}
	const sum = "ed7002b439e9ac845f22357d822bac1444730fbdb6016d3ec9432297b9ec9f73" // Of "content".
	for name, test := range map[string]struct {
		data []byte
		want string
	}{
		"a file outside the folder": {write(map[string]string{"../../evil": sum}, "../../evil"), "outside its folder"},
		"a file not in the list":    {write(map[string]string{"a": sum}, "a", "b"), "not in its list"},
		"an outside file unlisted":  {write(map[string]string{"a": sum}, "a", "../b"), "not in its list"},
		"a file twice":              {write(map[string]string{"a": sum}, "a", "a"), "not in its list"},
		"a file that is missing":    {write(map[string]string{"a": sum, "b": sum}, "a"), "lacks b"},
		"a damaged file":            {write(map[string]string{"a": strings.Repeat("0", 64)}, "a"), "damaged"},
	} {
		installation := installed(t, "1.0.0")
		_, err := installation.Stage(t.Context(), open(t, test.data))
		assert.ErrorContains(t, err, test.want, name)
		assert.Equal(t, "1.0.0", versions(t, installation), name)
	}
	installation := installed(t, "1.0.0")
	_, err := installation.Stage(t.Context(), open(t, write(map[string]string{"a": sum}, "a")))
	assert.NoError(t, err, "the same package without a fault")
}

func TestFind(t *testing.T) {
	installation := installed(t, "1.0.0")
	found, version := find(filepath.Join(installation.VersionFolder("1.0.0"), "galaxia-fms"))
	require.NotNil(t, found)
	assert.Equal(t, "1.0.0", version)
	assert.Equal(t, installation.Data, found.Data)
	found, _ = find(filepath.Join(t.TempDir(), "galaxia-fms"))
	assert.Nil(t, found)
	// Data that points nowhere, or a version that is a path, is no installation.
	for _, text := range []string{"", `{"kind":"field-pc","current":"1.0.0","data":"x"}`,
		`{"kind":"field-pc","current":"../1.0.0","data":"/x"}`, `{"kind":"other","current":"1.0.0","data":"/x"}`} {
		require.NoError(t, os.WriteFile(filepath.Join(installation.root, stateFile), []byte(text), 0o644))
		_, err := Open(installation.root)
		assert.Error(t, err, text)
	}
}

// github plays a release with a package.
type github struct {
	tag, sums, digest string
	data              []byte
	slow              bool
	signature         string // Instead of a good one; "none" for a release without one.
}

// testSigningKey is the key of the test's releases.
var testSigningKey = ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))

func (hub *github) serve(t *testing.T) {
	testKey = base64.StdEncoding.EncodeToString(testSigningKey.Public().(ed25519.PublicKey))
	t.Cleanup(func() { testKey = "" })
	signed := ""
	if hub.signature != "none" {
		signed = `,{"name":"SHA256SUMS.txt.sig","browser_download_url":"http://%[3]s/f/SHA256SUMS.txt.sig"}`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch filepath.Base(r.URL.Path) {
		case "latest":
			name := PackageName(FieldPc, strings.TrimPrefix(hub.tag, "v"))
			fmt.Fprintf(w, `{"tag_name":%q,"assets":[{"name":%q,"browser_download_url":"http://%s/f/%s","digest":%[5]q},
				{"name":"SHA256SUMS.txt","browser_download_url":"http://%[3]s/f/SHA256SUMS.txt"}`+signed+`]}`, hub.tag, name,
				r.Host, name, hub.digest)
		case "SHA256SUMS.txt":
			fmt.Fprint(w, hub.sums)
		case SignatureFile:
			if hub.signature != "" {
				fmt.Fprint(w, hub.signature)
				return
			}
			_, _ = w.Write(Sign(testSigningKey, []byte(hub.sums)))
		default:
			if hub.slow {
				w.(http.Flusher).Flush()
				<-r.Context().Done()
				return
			}
			_, _ = w.Write(hub.data)
		}
	}))
	oldLatest, oldPrefix := latestUrl, downloadPrefix
	latestUrl, downloadPrefix = server.URL+"/latest", server.URL+"/f/"
	t.Cleanup(func() {
		latestUrl, downloadPrefix = oldLatest, oldPrefix
		server.CloseClientConnections()
		server.Close()
	})
}

func sumOf(t *testing.T, data []byte) string {
	path := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(path, data, 0o644))
	sum, err := hashFile(path)
	require.NoError(t, err)
	return sum
}

func TestFetch(t *testing.T) {
	data := packageOf(t, FieldPc, "1.1.0", map[string]string{"a.txt": "new"})
	name, right := PackageName(FieldPc, "1.1.0"), sumOf(t, data)
	other := strings.Repeat("ab", 32)
	stranger := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{8}, ed25519.SeedSize))
	good := right + "  " + name + "\n"
	for title, test := range map[string]struct {
		hub  github
		want string
	}{
		"right":                       {github{tag: "v1.1.0", data: data, sums: other + "  other.zip\n" + right + "  " + name + "\n", digest: "sha256:" + right}, ""},
		"right, GitHub says none":     {github{tag: "v1.1.0", data: data, sums: right + " *" + name + "\n"}, ""},
		"a wrong checksum":            {github{tag: "v1.1.0", data: data, sums: other + "  " + name}, "checksum is wrong"},
		"no checksum":                 {github{tag: "v1.1.0", data: data, sums: other + "  other.zip"}, "does not have"},
		"no checksum but text":        {github{tag: "v1.1.0", data: data, sums: "hello  " + name}, "does not have"},
		"GitHub counted another":      {github{tag: "v1.1.0", data: data, sums: right + "  " + name, digest: "sha256:" + other}, "different checksums"},
		"no signature":                {github{tag: "v1.1.0", data: data, sums: good, signature: "none"}, "not signed yet"},
		"a stranger's signature":      {github{tag: "v1.1.0", data: data, sums: good, signature: string(Sign(stranger, []byte(good)))}, "not signed with Galaxia's own key"},
		"an older list's signature":   {github{tag: "v1.1.0", data: data, sums: good, signature: string(Sign(testSigningKey, []byte(other+"  "+name+"\n")))}, "not signed with Galaxia's own key"},
		"a bare signature":            {github{tag: "v1.1.0", data: data, sums: good, signature: base64.StdEncoding.EncodeToString(ed25519.Sign(testSigningKey, []byte(good)))}, "not signed with Galaxia's own key"},
		"text for a signature":        {github{tag: "v1.1.0", data: data, sums: good, signature: "hello"}, "not signed with Galaxia's own key"},
		"half a download":             {github{tag: "v1.1.0", data: data[:len(data)/2], sums: right + "  " + name}, "checksum is wrong"},
		"another version in the file": {github{tag: "v1.2.0", data: data, sums: right + "  " + PackageName(FieldPc, "1.2.0")}, "holds version 1.1.0"},
	} {
		t.Run(title, func(t *testing.T) {
			test.hub.serve(t)
			installation := installed(t, "1.0.0")
			available, err := Latest(t.Context(), FieldPc)
			require.NoError(t, err)
			version, err := installation.Fetch(t.Context(), available, func(int64, int64) {})
			if test.want == "" {
				assert.NoError(t, err)
				assert.Equal(t, "1.1.0", version)
				assert.Equal(t, "1.0.0 1.1.0", versions(t, installation))
				return
			}
			assert.ErrorContains(t, err, test.want)
			assert.Equal(t, "1.0.0", versions(t, installation), "nothing is left of it")
		})
	}
}

func TestLatestWithoutAPackage(t *testing.T) {
	(&github{tag: "v1.1.0"}).serve(t)
	available, err := Latest(t.Context(), DriverStationPc)
	assert.NoError(t, err)
	assert.NotEmpty(t, available.Problem, "the release has none for this kind")
	(&github{tag: "nightly"}).serve(t)
	_, err = Latest(t.Context(), FieldPc)
	assert.ErrorContains(t, err, "no version number")
}

func TestLatestAfterTheRepositoryMoved(t *testing.T) {
	(&github{tag: "v1.1.0"}).serve(t)
	// What GitHub answers names another place than the one this program knows.
	downloadPrefix = "https://github.com/old-owner/galaxia-fms/releases/download/"
	available, err := Latest(t.Context(), FieldPc)
	assert.NoError(t, err)
	assert.Empty(t, available.Problem)
	assert.Equal(t, downloadPrefix+"v1.1.0/"+PackageName(FieldPc, "1.1.0"), available.packageUrl)
	assert.Equal(t, downloadPrefix+"v1.1.0/"+ChecksumsFile, available.checksumsUrl)
	assert.Equal(t, downloadPrefix+"v1.1.0/"+SignatureFile, available.signatureUrl)
}

func TestUpdaterKeepsToTheMatch(t *testing.T) {
	data := packageOf(t, FieldPc, "1.1.0", map[string]string{"a.txt": "new"})
	hub := &github{tag: "v1.1.0", data: data, slow: true, sums: sumOf(t, data) + "  " + PackageName(FieldPc, "1.1.0")}
	hub.serve(t)
	oldEvery := readyEvery
	readyEvery = 20 * time.Millisecond
	t.Cleanup(func() { readyEvery = oldEvery })
	match := make(chan error, 1)
	match <- errors.New("a match is running")
	installation := installed(t, "1.0.0")
	updater := &Updater{Installation: installation, Version: "1.0.0",
		Ready: func(context.Context) error { err := <-match; match <- err; return err },
		Close: func(context.Context) ([]Running, error) { t.Error("closed"); return nil, errors.New("no") },
		Quit:  func() { t.Error("quit") }, Reopen: func([]Running) {},
	}
	assert.Error(t, updater.Install(t.Context()), "nothing was looked for yet")
	assert.NoError(t, updater.Check(t.Context()))
	assert.ErrorContains(t, updater.Install(t.Context()), "a match is running")
	assert.Empty(t, updater.Status().Phase)
	assert.ErrorContains(t, updater.Back(t.Context(), false), "no earlier version")

	<-match
	match <- nil
	assert.NoError(t, updater.Install(t.Context()))
	assert.ErrorIs(t, updater.Install(t.Context()), errUnderWay)
	<-match
	match <- errors.New("a match is running") // It starts during the download.
	assert.Eventually(t, func() bool { return updater.Status().Phase == "" }, 5*time.Second, 10*time.Millisecond)
	assert.Contains(t, updater.Status().Problem, "a match is running")
	assert.Equal(t, "1.0.0", versions(t, installation))
}

func TestUpdaterThatCannotClose(t *testing.T) {
	installation := installed(t, "1.0.0")
	_, err := installation.Stage(t.Context(), open(t, packageOf(t, FieldPc, "1.1.0", map[string]string{"a": "b"})))
	require.NoError(t, err)
	reopened := make(chan []Running, 1)
	updater := &Updater{Installation: installation, Version: "1.0.0", Ready: func(context.Context) error { return nil },
		Close:  func(context.Context) ([]Running, error) { return []Running{{Name: "fms"}}, nil },
		Reopen: func(programs []Running) { reopened <- programs },
		Quit:   func() { t.Error("it quit with nobody to start it again") },
	}
	// There is no galaxia-setup here to go on.
	assert.NoError(t, updater.Use(t.Context(), "1.1.0"))
	select {
	case programs := <-reopened:
		assert.Len(t, programs, 1)
	case <-time.After(5 * time.Second):
		t.Fatal("Galaxia FMS was closed and not opened again")
	}
	assert.Eventually(t, func() bool { return updater.Status().Phase == "" }, 5*time.Second, 10*time.Millisecond)
	assert.NotEmpty(t, updater.Status().Problem)
	assert.NoFileExists(t, filepath.Join(installation.root, planFile))
	assert.Error(t, updater.Use(t.Context(), "../1.1.0"))
}

func TestNotInstalled(t *testing.T) {
	updater := &Updater{Version: "", Ready: func(context.Context) error { return nil }}
	assert.False(t, updater.Status().Installed)
	assert.ErrorIs(t, updater.Check(t.Context()), errNotInstalled)
	assert.ErrorIs(t, updater.Install(t.Context()), errNotInstalled)
	assert.ErrorIs(t, updater.Back(t.Context(), false), errNotInstalled)
}

func TestSwitchWithoutPrograms(t *testing.T) {
	installation := installed(t, "1.0.0")
	require.NoError(t, os.WriteFile(filepath.Join(installation.Data, "event.db"), []byte("matches"), 0o644))
	assert.False(t, installation.Switch(Plan{To: "1.1.0"}).Ok, "it is not there")
	assert.Equal(t, "1.0.0", installation.Current)
	for i := 1; i <= keptBackups+2; i++ {
		version := fmt.Sprintf("1.%d.0", i)
		_, err := installation.Stage(t.Context(), open(t, packageOf(t, FieldPc, version, map[string]string{"a": version})))
		require.NoError(t, err)
		result := installation.Switch(Plan{To: version})
		assert.True(t, result.Ok, result.Message)
	}
	again, err := Open(installation.root)
	require.NoError(t, err)
	assert.Equal(t, "1.7.0", again.Current)
	assert.Equal(t, "1.6.0", again.Previous)
	assert.Equal(t, "1.6.0 1.7.0", versions(t, installation))
	copies, err := os.ReadDir(installation.backupsFolder())
	assert.NoError(t, err)
	assert.Len(t, copies, keptBackups)
	data, err := os.ReadFile(filepath.Join(installation.Data, "event.db"))
	assert.NoError(t, err)
	assert.Equal(t, "matches", string(data))
}

func TestCloseFms(t *testing.T) {
	status, body := http.StatusOK, `{}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "Bearer secret", r.Header.Get("Authorization"))
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}))
	defer server.Close()
	assert.NoError(t, CloseFms(t.Context(), server.URL+"/", "secret"))
	status, body = http.StatusConflict, `{"error":"a match is running"}`
	assert.EqualError(t, CloseFms(t.Context(), server.URL, "secret"), "a match is running")
	for _, status = range []int{http.StatusNotFound, http.StatusSeeOther, http.StatusUnauthorized} {
		body = "" // An older Galaxia FMS, or one that wants a login.
		assert.ErrorContains(t, CloseFms(t.Context(), server.URL, "secret"), "close its window")
	}
}

// Without a key a program accepts no release, whatever its signature.
func TestNoSigningKey(t *testing.T) {
	keys, file := testKey, signingKeysFile
	testKey, signingKeysFile = "", "# only a comment\n"
	t.Cleanup(func() { testKey, signingKeysFile = keys, file })
	assert.Empty(t, SigningKeys())
	assert.Error(t, CheckSignature(SigningKeys(), []byte("list"), Sign(testSigningKey, []byte("list"))))
}

// A line that is no key and no comment would be passed over in silence, and with it every update.
func TestSigningKeysRead(t *testing.T) {
	lines := 0
	for line := range strings.Lines(signingKeysFile) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			lines++
		}
	}
	assert.Len(t, SigningKeys(), lines)
}

// files sets the data folder's files, and data reads one.
func files(t *testing.T, installation *Installation, content string) {
	for _, name := range []string{"event.db", "galaxia-field.yaml"} {
		require.NoError(t, os.WriteFile(filepath.Join(installation.Data, name), []byte(content), 0o644))
	}
}

func data(t *testing.T, installation *Installation) string {
	event, err := os.ReadFile(filepath.Join(installation.Data, "event.db"))
	require.NoError(t, err)
	settings, err := os.ReadFile(filepath.Join(installation.Data, "galaxia-field.yaml"))
	require.NoError(t, err)
	assert.Equal(t, string(event), string(settings), "from one moment")
	return string(event)
}

func stage(t *testing.T, installation *Installation, version string) {
	_, err := installation.Stage(t.Context(), open(t, packageOf(t, FieldPc, version, map[string]string{"a": version})))
	require.NoError(t, err)
}

func TestBackWithTheDataFromBefore(t *testing.T) {
	installation := installed(t, "1.0.0")
	stage(t, installation, "1.1.0")
	files(t, installation, "before")
	require.True(t, installation.Switch(Plan{To: "1.1.0"}).Ok)
	files(t, installation, "after")
	updater := &Updater{Installation: installation, Version: "1.1.0"}
	require.NotNil(t, updater.Status().Copied)
	name, _ := installation.beforeUpdate()

	assert.False(t, installation.Switch(Plan{To: "1.0.0", Restore: "../x"}).Ok)
	assert.False(t, installation.Switch(Plan{To: "1.0.0", Restore: "nothing"}).Ok)
	assert.Equal(t, "1.1.0", installation.Current)
	assert.Equal(t, "after", data(t, installation))

	for i := range keptBackups { // Updates that did not work left copies too.
		failed := time.Now().Format(copyTime) + fmt.Sprintf(" to 1.2.%d", i)
		require.NoError(t, os.Mkdir(filepath.Join(installation.backupsFolder(), failed), 0o700))
	}
	time.Sleep(1100 * time.Millisecond) // The copies are named after the second.
	result := installation.Switch(Plan{To: "1.0.0", Restore: name})
	assert.True(t, result.Ok, result.Message)
	assert.Equal(t, "before", data(t, installation))
	left, _ := filepath.Glob(filepath.Join(installation.Data, "*.putback"))
	assert.Empty(t, left)
	// And what was done since is kept too.
	name, _ = installation.beforeUpdate()
	event, err := os.ReadFile(filepath.Join(installation.backupsFolder(), name, "event.db"))
	assert.NoError(t, err)
	assert.Equal(t, "after", string(event))
}

// A version that does not start may have written to the data already.
func TestAVersionThatDoesNotStartGivesTheDataBack(t *testing.T) {
	installation := installed(t, "1.0.0")
	stage(t, installation, "1.1.0")
	files(t, installation, "before")
	atStep = func(step string) {
		if step == "saved" {
			files(t, installation, "touched")
		}
	}
	t.Cleanup(func() { atStep = func(string) {} })
	// The packages here hold no program.
	result := installation.Switch(Plan{To: "1.1.0", Programs: []Running{{Name: "field", Url: "http://127.0.0.1:1/"}}})
	assert.False(t, result.Ok)
	assert.Equal(t, "1.0.0", installation.Current)
	assert.Equal(t, "before", data(t, installation))
}

// A switch that is ended at any step, as by a power cut, leaves one whole version and data from one moment.
func TestSwitchEndedAtEachStep(t *testing.T) {
	t.Cleanup(func() { atStep = func(string) {} })
	for _, step := range []string{"closed", "copied", "restored", "saved"} {
		installation := installed(t, "1.0.0")
		stage(t, installation, "1.1.0")
		files(t, installation, "old")
		require.True(t, installation.Switch(Plan{To: "1.1.0"}).Ok)
		files(t, installation, "new")
		name, _ := installation.beforeUpdate()
		time.Sleep(1100 * time.Millisecond)
		atStep = func(at string) {
			if at == step {
				panic("the power is gone")
			}
		}
		assert.Panics(t, func() { installation.Switch(Plan{To: "1.0.0", Restore: name}) }, step)
		atStep = func(string) {}
		after, err := Open(installation.root)
		require.NoError(t, err, step)
		assert.NoError(t, after.Verify(after.Current), step)
		want := map[string]string{"closed": "1.1.0 new", "copied": "1.1.0 new", "restored": "1.1.0 old", "saved": "1.0.0 old"}
		assert.Equal(t, want[step], after.Current+" "+data(t, installation), step)
		// The next change goes as ever.
		time.Sleep(1100 * time.Millisecond)
		assert.True(t, after.Switch(Plan{To: map[string]string{"1.0.0": "1.1.0", "1.1.0": "1.0.0"}[after.Current]}).Ok, step)
	}
}

func TestRepair(t *testing.T) {
	installation := installed(t, "1.0.0")
	pack := packageOf(t, FieldPc, "1.0.0", map[string]string{"a.txt": "1.0.0"})
	require.NoError(t, os.WriteFile(filepath.Join(installation.VersionFolder("1.0.0"), "a.txt"), []byte("x"), 0o644))
	require.Error(t, installation.Verify("1.0.0"))
	other := packageOf(t, FieldPc, "1.1.0", map[string]string{"a.txt": "1.1.0"})
	assert.ErrorContains(t, installation.Repair(t.Context(), open(t, other)), "its own setup program")
	assert.NoError(t, installation.Repair(t.Context(), open(t, pack)))
	assert.NoError(t, installation.Verify("1.0.0"))
	require.NoError(t, os.RemoveAll(installation.VersionFolder("1.0.0")))
	assert.NoError(t, installation.Repair(t.Context(), open(t, pack)), "all of it is gone")
	assert.NoError(t, installation.Verify("1.0.0"))
	assert.Equal(t, "1.0.0", versions(t, installation))
}

func TestStranger(t *testing.T) {
	installation := New("/programs/Galaxia", "/data", FieldPc)
	ours := Copy{Name: "fms", Folder: filepath.Join("/programs/galaxia", "versions", "1.0.0")}
	copied := Copy{Name: "fms", Folder: "/documents/galaxia"}
	assert.Nil(t, installation.stranger("fms", []Copy{ours}))
	assert.Nil(t, installation.stranger("field", []Copy{ours, copied}))
	assert.Equal(t, "/documents/galaxia", installation.stranger("fms", []Copy{ours, copied}).Folder)
	assert.Equal(t, "ds", nameOf(Program("Galaxia-DS")))
	assert.Empty(t, nameOf("notepad"))
}

func TestOthers(t *testing.T) {
	var others Others
	request := func(address, name, version string) *http.Request {
		r := httptest.NewRequest("GET", "/api/state", nil)
		r.RemoteAddr = address + ":1234"
		r.Header.Set(computerHeader, name)
		r.Header.Set(versionHeader, version)
		return r
	}
	others.Heard(request("10.0.100.20", "DS-1", "1.0.0"), "Driver station")
	others.Heard(request("10.0.100.21", "DS\n2", "x"), "Driver station")
	others.Joined(request("10.0.100.22", "", ""), "Driver station", "ds-3")
	others.Heard(request("10.0.100.23", "", ""), "Driver station") // A phone's browser.
	updater := &Updater{Installation: installed(t, "1.1.0"), Version: "1.1.0", Others: others.List}
	var lines []string
	for _, other := range updater.Status().Others {
		lines = append(lines, fmt.Sprintf("%s|%s|%s|%d", other.Address, strings.TrimSpace(other.Title+" "+other.Name), other.Version, min(1, max(-1, other.Order))))
	}
	assert.Equal(t, []string{"10.0.100.20|Driver station DS-1|1.0.0|-1", "10.0.100.21|Driver station DS2||-1",
		"10.0.100.22|Driver station||-1"}, lines)
}

// The computers that are off right after this one was updated are the ones to remember.
func TestOthersAreKept(t *testing.T) {
	file := filepath.Join(t.TempDir(), "computers.json")
	hear := func(others *Others, address, name, version string) {
		r := httptest.NewRequest("GET", "/api/state", nil)
		r.RemoteAddr = address + ":1234"
		r.Header.Set(computerHeader, name)
		r.Header.Set(versionHeader, version)
		others.Joined(r, "Driver station", "ds-1")
	}
	var others Others
	others.Keep(file)
	hear(&others, "10.0.100.20", "", "")
	hear(&others, "10.0.100.21", "DS-1", "1.0.0") // The same computer, updated and on another address.
	hear(&others, "10.1.0.5", "DS-1", "1.0.0")    // Now on its station's network.

	r := httptest.NewRequest("GET", "/api/state", nil)
	Announce(r, "1.0.0", "ds-1")
	assert.Equal(t, "ds-1", r.Header.Get(idHeader))
	var again Others
	again.Keep(file)
	list := again.List()
	require.Len(t, list, 1)
	assert.Equal(t, "10.1.0.5", list[0].Address)
	assert.False(t, list[0].Away)
	hear(&again, "10.1.0.5", "", "") // Back to a program that says nothing.
	require.Len(t, again.List(), 1)
	assert.Empty(t, again.List()[0].Version)
	again.heard["id ds-1"] = Other{Address: "10.1.0.5", Seen: time.Now().Add(-time.Hour)}
	assert.True(t, again.List()[0].Away)
	again.Forget("10.1.0.5")
	assert.Empty(t, again.List())
	again.heard["x"] = Other{Seen: time.Now().Add(-2 * forgetAfter)}
	assert.Empty(t, again.List())
}
