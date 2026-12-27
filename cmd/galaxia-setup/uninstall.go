package main

import (
	"errors"
	"fmt"
	"github.com/DavidMasin/galaxia-fms/update"
	"os"
	"path/filepath"
	"strings"
)

// uninstall removes the programs. Settings and data stay: they are the person's, and an uninstall may be only the
// first half of installing again.
func uninstall(withoutQuestions bool) error {
	quiet = withoutQuestions
	installation, err := here()
	if err != nil {
		return err
	}
	if installation.Kind == update.FieldPc && !quiet {
		if started, err := asAdministrator([]string{"uninstall"}); started || err != nil {
			return err
		}
	}
	job := &Job{release: &update.Release{Kind: installation.Kind}}
	if open := job.open(); len(open) > 0 {
		return fmt.Errorf("%s runs now: close it first", strings.Join(open, " and "))
	}
	if !quiet && !ask("Uninstall Galaxia", "Remove Galaxia's programs from this "+installation.Kind.Title()+
		"?\n\nYour settings and data stay in "+installation.Data+".") {
		return nil
	}
	if err = unsettleWindows(installation); err != nil {
		return err
	}
	// installed.json goes first: without it nothing here counts as installed, should the rest be cut short.
	if err = os.Remove(filepath.Join(installation.Root(), "installed.json")); err != nil {
		return err
	}
	for _, name := range []string{"versions", "icons", "switch.log", "switch.json"} {
		err = errors.Join(err, os.RemoveAll(filepath.Join(installation.Root(), name)))
	}
	if err != nil {
		return fmt.Errorf("some files could not be removed: %w", err)
	}
	removeSelf(installation.Root())
	if !quiet {
		showMessage("Uninstall Galaxia", "The programs are removed. Your settings and data are in "+installation.Data+
			".", false)
	}
	return nil
}
