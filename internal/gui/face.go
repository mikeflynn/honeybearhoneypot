package gui

import (
	"image"

	fyne "fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
)

// faceView is a bear's image with small patches over parts of the face that
// can be flicked on and off to animate it: a closed mouth for talking bears,
// and closed or glancing eyes for bears with the standard open eyes.
type faceView struct {
	view  *fyne.Container
	mouth *canvas.Image           // nil if the bear doesn't talk
	eyes  [eyeKinds]*canvas.Image // nil entries if it can't blink
}

func (f *faceView) hasEyes() bool { return f != nil && f.eyes[eyesClosed] != nil }

// newFaceView puts the patches (either may be nil) over face, all hidden.
func newFaceView(face *canvas.Image, mouth image.Image, eyes *eyePatches) *faceView {
	f := &faceView{}
	lay := &regionLayout{}
	objects := []fyne.CanvasObject{face}
	patch := func(img image.Image, region image.Rectangle) *canvas.Image {
		p := canvas.NewImageFromImage(img)
		p.FillMode = canvas.ImageFillStretch
		p.Hide()
		objects = append(objects, p)
		lay.regions = append(lay.regions, region)
		return p
	}
	if mouth != nil {
		f.mouth = patch(mouth, mouthRegion)
	}
	if eyes != nil {
		for k := eyesClosed; k < eyeKinds; k++ {
			f.eyes[k] = patch(eyes.img[k], eyeRegion)
		}
	}
	f.view = container.New(lay, objects...)
	return f
}

// regionLayout stretches the face (the first object) over the whole area
// and puts each patch over its region of the 1280x720 template, scaled the
// same way.
type regionLayout struct {
	regions []image.Rectangle
}

func (l *regionLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	sx, sy := size.Width/templateW, size.Height/templateH
	objects[0].Move(fyne.NewPos(0, 0))
	objects[0].Resize(size)
	for i, r := range l.regions {
		objects[i+1].Move(fyne.NewPos(float32(r.Min.X)*sx, float32(r.Min.Y)*sy))
		objects[i+1].Resize(fyne.NewSize(float32(r.Dx())*sx, float32(r.Dy())*sy))
	}
}

func (l *regionLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return objects[0].MinSize()
}
