package main

import (
	"fmt"

	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/driver/desktop"
)

func main() {
	a := app.NewWithID("spike.fyne.probe")
	d, ok := a.Driver().(desktop.Driver)
	fmt.Println("desktop.Driver ok:", ok, "splash:", d != nil && ok)
	w := a.NewWindow("probe")
	dw, ok2 := w.(desktop.Window)
	fmt.Println("desktop.Window ok:", ok2, dw != nil)
	fmt.Println("scale:", a.Settings().Scale())
}
