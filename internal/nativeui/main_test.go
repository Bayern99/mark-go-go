package nativeui

import (
	"fmt"
	"os"
	"testing"

	"github.com/Bayern99/mark-go-go/internal/plates"
	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/portrait/hanfonts"
	"github.com/egoist/mygo"
)

func TestMain(m *testing.M) {
	if err := portrait.RegisterFonts(); err != nil {
		panic(err)
	}
	if err := hanfonts.Register(); err != nil {
		panic(err)
	}
	dir := os.Getenv(feedbackAppData)
	if dir == "" {
		os.Exit(m.Run())
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	result := make(chan int, 1)
	mygo.App.WhenReady(func() {
		go func() {
			result <- m.Run()
			mygo.App.Quit()
		}()
	})
	if err := mygo.App.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(<-result)
}

func newPlateShell(store *plates.Store, windowID string) *Shell {
	s := NewShell()
	s.Plates = store
	s.WindowID = windowID
	return s
}
