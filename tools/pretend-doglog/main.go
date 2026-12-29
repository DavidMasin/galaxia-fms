// pretend-doglog is a DogLog Cloud that is not there, to try what registers logs and films without David's team, its key
// or the internet.
//
//	go run ./tools/pretend-doglog -storage DIR    serves it, and writes its key where DogLog Studio would
//	go run ./tools/pretend-doglog -compare        says what DogLog changed in its API since it was last looked at
//	go run ./tools/pretend-doglog -compare -save  takes DogLog's description over into the repository
//
// -compare reads DogLog's public description and nothing else. It sends no key and needs none.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/DavidMasin/galaxia-fms/tools/pretend-doglog/pretend"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8797", "where to serve")
	storage := flag.String("storage", "", "the folder that stands for the team storage; without it the key is printed")
	compare := flag.Bool("compare", false, "compare DogLog's description of its API with the saved one, and end")
	save := flag.Bool("save", false, "with -compare: save DogLog's description to doglog/openapi.json")
	flag.Parse()
	if *compare {
		same, err := compareWithDogLog(doglog.Cloud+"/v1/openapi.json", *save, os.Stdout)
		if err != nil {
			log.Fatal(err)
		}
		if !same {
			os.Exit(1)
		}
		return
	}
	if err := serve(*listen, *storage); err != nil {
		log.Fatal(err)
	}
}

func serve(listen, storage string) error {
	cloud := pretend.New()
	if storage == "" {
		fmt.Println("The key, which is worth nothing anywhere else:", cloud.Key())
		cloud.NewKey = func(key string) { fmt.Println("The new key:", key) }
	} else {
		root, err := openStorage(storage)
		if err != nil {
			return err
		}
		defer root.Close()
		write := func(key string) error {
			if err := root.WriteFile(".doglog/api-key", []byte(key+"\n"), 0o600); err != nil {
				return fmt.Errorf("the key cannot be written into the storage: %w", err)
			}
			return nil
		}
		if err := write(cloud.Key()); err != nil {
			return err
		}
		cloud.NewKey = func(key string) {
			if err := write(key); err != nil {
				log.Print(err)
			}
		}
		cloud.Exists = func(path string) bool {
			info, err := root.Stat(filepath.FromSlash(path))
			return err == nil && info.Mode().IsRegular()
		}
	}
	listener, err := net.Listen("tcp", listen)
	if err != nil {
		return err
	}
	fmt.Printf("The pretend DogLog Cloud is at http://%s\n", listener.Addr())
	server := &http.Server{Handler: cloud, ReadHeaderTimeout: 5 * time.Second}
	return server.Serve(listener)
}

func openStorage(folder string) (*os.Root, error) {
	if err := os.MkdirAll(filepath.Join(folder, ".doglog"), 0o755); err != nil {
		return nil, err
	}
	return os.OpenRoot(folder)
}

func compareWithDogLog(address string, save bool, out io.Writer) (same bool, err error) {
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Get(address)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return false, fmt.Errorf("DogLog answered %s", response.Status)
	}
	now, err := io.ReadAll(io.LimitReader(response.Body, 8<<20))
	if err != nil {
		return false, err
	}
	lines, err := pretend.Compare([]byte(doglog.OpenAPI), now)
	if err != nil {
		return false, err
	}
	if len(lines) == 0 {
		fmt.Fprintln(out, "DogLog's API is as it was on", doglog.OpenAPIDate)
		return true, nil
	}
	fmt.Fprintf(out, "DogLog changed its API since %s:\n", doglog.OpenAPIDate)
	for _, line := range lines {
		fmt.Fprintln(out, " ", line)
	}
	if save {
		file := filepath.Join("doglog", "openapi.json")
		if _, err := os.Stat(file); err != nil {
			return false, errors.New("-save works in the folder of the repository only")
		}
		if err := os.WriteFile(file, now, 0o644); err != nil {
			return false, err
		}
		fmt.Fprintln(out, "Saved. Put today's date into OpenAPIDate in doglog/changes.go and run go test ./doglog.")
	}
	return false, nil
}
