package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/mmp/vice/util"

	"github.com/mmp/vice/atc/models"
)

// getSpeech downloads the speech models that are missing. This and the same
// button in the settings are the only things that use the internet.
func getSpeech(all bool) error {
	dir := util.GetResourcePath("models")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	got := 0
	for _, m := range models.All {
		if m.Optional && !all || models.Installed(dir, m) {
			continue
		}
		fmt.Printf("%s\n  license %s, by %s\n  from %s\n", m.Title, m.License, m.Credit, m.URL)
		if err := models.Get(ctx, dir, m, func(m models.Model, n int64) {
			fmt.Printf("\r  %d of %d MB", n>>20, m.Size>>20)
		}); err != nil {
			fmt.Println()
			return err
		}
		fmt.Println(", checked and unpacked")
		got++
	}
	if got == 0 {
		fmt.Println("The speech models are there already.")
		return nil
	}
	fmt.Println("Done. Start the program again.")
	return nil
}
