package main

import (
	"flag"
	"log"

	"github.com/Bayern99/mark-go-go/internal/portrait"
	"github.com/Bayern99/mark-go-go/internal/portrait/portraitgallery"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func main() {
	spaceName := flag.String("space", portrait.DefaultSpace.Name, "Portrait Space name")
	dark := flag.Bool("dark", false, "Use the dark appearance")
	flag.Parse()
	space, ok := portrait.SpaceNamed(*spaceName)
	if !ok {
		log.Fatalf("unknown Space %q", *spaceName)
	}
	if err := portrait.RegisterFonts(); err != nil {
		log.Fatal(err)
	}
	mygo.NewWindow(mygo.WindowOptions{
		Title: "Portrait Visual Gallery", Width: 1360, Height: 900,
		Content: ui.View(func() {
			portrait.SetTheme(space, *dark)
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(16), s.Gap(16), s.Align(s.Start)).Children(func() {
					portraitgallery.MaterialRoles()
					for _, surface := range portraitgallery.Surfaces {
						for _, component := range portraitgallery.Components() {
							if component.ValidateSurface(surface) == nil {
								portraitgallery.Sheet(component.Name, portraitgallery.Default, surface)
							}
						}
					}
				})
			})
		}),
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
