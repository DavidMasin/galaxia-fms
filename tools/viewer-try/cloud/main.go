//go:build doglog

// cloud is DogLog's Cloud and a team's bucket that are not there, with the key where Studio puts it. For try.mjs, which
// builds it with -tags doglog where the version to try has these packages.
package main

import (
	"encoding/json"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog/storage/pretends3"
	"github.com/DavidMasin/galaxia-fms/tools/pretend-doglog/pretend"
	"log"
	"net/http"
)

func main() {
	cloud, bucket := pretend.New(), pretends3.New("films", "viewer-try-key", "viewer-try-secret")
	bucket.Set(".doglog/api-key", []byte(cloud.Key()))
	serve := func(address string, handler http.Handler) { log.Fatal(http.ListenAndServe(address, handler)) }
	go serve("127.0.0.1:8797", cloud)
	go serve("127.0.0.1:8798", bucket)
	fmt.Println("ready")
	serve("127.0.0.1:8789", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		sizes := map[string]int{}
		for _, path := range bucket.Objects() {
			sizes[path] = len(bucket.Get(path).Data)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"objects": sizes, "unfinished": bucket.Unfinished(), "key": cloud.Key()})
	}))
}
