package camera

import (
	"context"
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/doglog"
	"github.com/DavidMasin/galaxia-fms/doglog/settings"
	"github.com/DavidMasin/galaxia-fms/doglog/storage"
	"io"
	"os"
	"path/filepath"
)

// The real storage and DogLog's real Cloud behind the page "DogLog".

func init() {
	doglogParts = &DoglogParts{
		Store: openDoglogStore,
		Cloud: openDoglogCloud,
		SaveCredentials: func(endpoint, bucket, id, secret string) error {
			return storage.SaveCredentials(endpoint, bucket, storage.Credentials{AccessKeyID: id, SecretAccessKey: secret})
		},
		HasCredentials: func(endpoint, bucket string) bool {
			_, err := storage.LoadCredentials(endpoint, bucket)
			return err == nil
		},
		ForgetCredentials: storage.ForgetCredentials,
	}
}

// doglogRehearsal is another address than DogLog's own, to try things out against tools/pretend-doglog. Only somebody who
// starts the program can give it: no page and no settings file does.
func doglogRehearsal() string { return os.Getenv("GALAXIA_DOGLOG_API") }

type pageStore struct{ storage.Store }

func openDoglogStore(chosen settings.Storage) (DoglogStore, error) {
	store, err := storage.New(storage.Config{Kind: chosen.Kind, Endpoint: chosen.Endpoint, Region: chosen.Region,
		Bucket: chosen.Bucket, Root: chosen.Root, Folder: chosen.Folder,
		State: filepath.Join(os.TempDir(), "galaxia-doglog-check"), AllowHTTP: doglogRehearsal() != ""})
	if err != nil {
		return nil, storeTrouble(err)
	}
	return pageStore{store}, nil
}

// storeTrouble says which kind of trouble it is, and keeps the storage's own sentence.
func storeTrouble(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, storage.ErrNoKey):
		return fmt.Errorf("%w: %w", ErrDoglogNoKey, err)
	case errors.Is(err, storage.ErrRefused), errors.Is(err, storage.ErrNoCredentials):
		return fmt.Errorf("%w: %w", ErrDoglogRefused, err)
	case storage.Temporary(err):
		return fmt.Errorf("%w: %w", ErrDoglogLater, err)
	}
	return err
}

func (store pageStore) List(ctx context.Context, folder string) ([]string, error) {
	found, err := store.Store.List(ctx, folder)
	paths := make([]string, len(found))
	for i, one := range found {
		paths[i] = one.Path
	}
	return paths, storeTrouble(err)
}

func (store pageStore) Put(ctx context.Context, path, file string) error {
	_, err := store.Store.Put(ctx, path, file, nil)
	return storeTrouble(err)
}

func (store pageStore) Read(ctx context.Context, path string) ([]byte, error) {
	body, err := store.Store.Open(ctx, path)
	if err != nil {
		return nil, storeTrouble(err)
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, 1<<20))
	return data, storeTrouble(err)
}

func (store pageStore) Remove(ctx context.Context, path string) error {
	return storeTrouble(store.Store.Remove(ctx, path))
}

func (store pageStore) Key(ctx context.Context) (string, error) {
	key, err := store.Store.Key(ctx)
	return key, storeTrouble(err)
}

type pageCloud struct{ client *doglog.Client }

func openDoglogCloud(key func(context.Context) (string, error)) (DoglogCloud, error) {
	address := doglogRehearsal()
	if address == "" {
		address = doglog.Cloud
	}
	client, err := doglog.New(address, key)
	if err != nil {
		return nil, err
	}
	client.AllowHTTP = doglogRehearsal() != ""
	return pageCloud{client}, nil
}

func cloudTrouble(err error) error {
	var said *doglog.Error
	if !errors.As(err, &said) {
		return err
	}
	switch said.Try {
	case doglog.KeyNeeded:
		return fmt.Errorf("%w: %w", ErrDoglogRefused, err)
	case doglog.Later:
		return fmt.Errorf("%w: %w", ErrDoglogLater, err)
	}
	return err
}

func (cloud pageCloud) Files(ctx context.Context) ([]DoglogFile, error) {
	listing, err := cloud.client.Runs(ctx)
	if err != nil {
		return nil, cloudTrouble(err)
	}
	files := []DoglogFile{}
	for _, run := range listing.Runs {
		for _, file := range run.Files {
			files = append(files, DoglogFile{Path: file.Path, RunID: run.ID, RunKey: run.Key})
		}
	}
	for _, file := range listing.Loose {
		files = append(files, DoglogFile{Path: file.Path})
	}
	return files, nil
}

func (cloud pageCloud) AddLog(ctx context.Context, path string, size int64, runKey string) error {
	return cloudTrouble(cloud.client.Apply(ctx, []doglog.Change{
		doglog.Add{Kind: doglog.Log, Path: path, Size: size, Run: &doglog.RunRef{Key: runKey}}}))
}

// Remove takes the file away. Cloud forgets a run with its last file.
func (cloud pageCloud) Remove(ctx context.Context, file DoglogFile) error {
	return cloudTrouble(cloud.client.Apply(ctx, []doglog.Change{doglog.Remove{File: doglog.FileRef{Path: file.Path}}}))
}
