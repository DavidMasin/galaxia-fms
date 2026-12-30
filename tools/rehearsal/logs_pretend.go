package main

import (
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog/storage/pretends3"
	"github.com/DavidMasin/galaxia-fms/tools/pretend-doglog/pretend"
)

const keyInStorage = ".doglog/api-key"

// newPretendInternet puts the pretended Cloud and storage together, as Studio does when somebody connects a storage: the
// Cloud's key lies in it.
func newPretendInternet() (*pretendInternet, error) {
	cloud, storage := pretend.New(), pretends3.New(pretendBucket, pretendKeyId, pretendSecretKey)
	storage.Set(keyInStorage, []byte(cloud.Key()))
	get := func(path string) ([]byte, bool) {
		object := storage.Get(path)
		if object == nil {
			return nil, false
		}
		return object.Data, true
	}
	return &pretendInternet{
		cloud: cloud, storage: storage, key: cloud.Key, object: get,
		objects: func() map[string]int64 {
			sizes := map[string]int64{}
			for _, path := range storage.Objects() {
				data, _ := get(path)
				sizes[path] = int64(len(data))
			}
			return sizes
		},
		changeKey: func() error {
			storage.Set(keyInStorage, []byte(cloud.ReplaceKey()))
			return nil
		},
		// The Cloud takes the next change and its answer is lost on the way.
		stumble: func() error { return cloud.Fail("500-after", 1) },
		tidy: func() error {
			if left := storage.Unfinished(); len(left) > 0 {
				return fmt.Errorf("%d unfinished uploads are left, which cost money: %v", len(left), left)
			}
			return nil
		},
	}, nil
}
