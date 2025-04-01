package ui

import (
	"fmt"
	"image"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
	"github.com/prosamik/productDemo/pkg/screen"
)

// Editor represents the recording editor window
type Editor struct {
	// The parent app
	app *App
	// The editor window
	window fyne.Window
	// The recorder with captured frames
	recorder *screen.Recorder
	// Current frame being displayed
	currentFrame int
	// Frame image canvas
	frameCanvas *canvas.Image
	// List of zoom points
	zoomPointsList *widget.List
	// Slider for selecting frames
	frameSlider *widget.Slider
	// Label showing current frame
	frameLabel *widget.Label
}

// NewEditor creates a new editor window
func NewEditor(parentApp *App, recorder *screen.Recorder) *Editor {
	editor := &Editor{
		app:          parentApp,
		recorder:     recorder,
		currentFrame: 0,
	}

	return editor
}

// Show displays the editor window
func (e *Editor) Show() {
	// Create window if it doesn't exist
	if e.window == nil {
		e.window = e.app.fyneApp.NewWindow("Recording Editor")
		e.window.Resize(fyne.NewSize(1000, 700))
		e.setupUI()
	}

	e.window.Show()
}

// setupUI creates and configures the editor UI
func (e *Editor) setupUI() {
	// Frame display
	e.frameCanvas = canvas.NewImageFromImage(nil)
	e.frameCanvas.FillMode = canvas.ImageFillContain

	// Frame navigation
	frameCount := e.recorder.GetFrameCount()

	e.frameSlider = widget.NewSlider(0, float64(frameCount-1))
	e.frameSlider.Step = 1
	e.frameSlider.OnChanged = func(value float64) {
		e.currentFrame = int(value)
		e.updateFrameDisplay()
	}

	e.frameLabel = widget.NewLabel("Frame: 0 / 0")

	prevButton := widget.NewButton("Previous", func() {
		if e.currentFrame > 0 {
			e.currentFrame--
			e.frameSlider.Value = float64(e.currentFrame)
			e.updateFrameDisplay()
		}
	})

	nextButton := widget.NewButton("Next", func() {
		if e.currentFrame < frameCount-1 {
			e.currentFrame++
			e.frameSlider.Value = float64(e.currentFrame)
			e.updateFrameDisplay()
		}
	})

	// Navigation controls
	navControls := container.NewHBox(
		prevButton,
		layout.NewSpacer(),
		e.frameLabel,
		layout.NewSpacer(),
		nextButton,
	)

	// Zoom points list
	e.zoomPointsList = widget.NewList(
		func() int {
			return len(e.recorder.GetZoomPoints())
		},
		func() fyne.CanvasObject {
			return container.NewHBox(
				widget.NewLabel("Frame:"),
				widget.NewLabel("0000"),
				widget.NewLabel("Position:"),
				widget.NewLabel("(0,0)"),
				widget.NewCheck("Enable Zoom", func(bool) {}),
				widget.NewButton("Jump", func() {}),
			)
		},
		func(i widget.ListItemID, o fyne.CanvasObject) {
			zoomPoints := e.recorder.GetZoomPoints()
			if i < len(zoomPoints) {
				zp := zoomPoints[i]
				box := o.(*fyne.Container)

				// Frame number
				frameLabel := box.Objects[1].(*widget.Label)
				frameLabel.SetText(fmt.Sprintf("%04d", zp.Frame))

				// Position
				posLabel := box.Objects[3].(*widget.Label)
				posLabel.SetText(fmt.Sprintf("(%d,%d)", zp.X, zp.Y))

				// Enable checkbox
				checkbox := box.Objects[4].(*widget.Check)
				checkbox.Checked = zp.ShouldZoom
				checkbox.OnChanged = func(checked bool) {
					e.recorder.UpdateZoomPoint(i, checked)
				}

				// Jump button
				jumpBtn := box.Objects[5].(*widget.Button)
				jumpBtn.OnTapped = func() {
					e.currentFrame = zp.Frame
					e.frameSlider.Value = float64(zp.Frame)
					e.updateFrameDisplay()
				}
			}
		},
	)

	// Export button
	exportBtn := widget.NewButton("Export Recording", func() {
		e.showSaveDialog()
	})

	// Layout
	// Left side: Frame display and navigation
	leftSide := container.NewBorder(
		nil, // Top
		container.NewVBox( // Bottom
			e.frameSlider,
			navControls,
		),
		nil,           // Left
		nil,           // Right
		e.frameCanvas, // Center
	)

	// Right side: Zoom points list
	rightSide := container.NewBorder(
		widget.NewLabel("Zoom Points"), // Top
		exportBtn,                      // Bottom
		nil,                            // Left
		nil,                            // Right
		e.zoomPointsList,               // Center
	)

	// Main layout: Split view
	split := container.NewHSplit(
		leftSide,
		rightSide,
	)
	split.Offset = 0.7 // 70% of width for the frame display

	e.window.SetContent(split)

	// Update display with first frame
	e.updateFrameDisplay()
}

// updateFrameDisplay updates the frame display with the current frame
func (e *Editor) updateFrameDisplay() {
	// Update frame image
	frame := e.recorder.GetFrame(e.currentFrame)
	if frame != nil {
		e.frameCanvas.Image = frame

		// Check if this frame is a zoom point
		for _, zp := range e.recorder.GetZoomPoints() {
			if zp.Frame == e.currentFrame && zp.ShouldZoom {
				// Apply zoom effect to the displayed image
				frameCopy := image.NewRGBA(frame.Bounds())
				copy(frameCopy.Pix, frame.Pix)
				e.recorder.GetZoomEffectFrame(frameCopy, zp.X, zp.Y)
				e.frameCanvas.Image = frameCopy
				break
			}
		}

		e.frameCanvas.Refresh()
	}

	// Update frame label
	e.frameLabel.SetText(fmt.Sprintf("Frame: %d / %d", e.currentFrame, e.recorder.GetFrameCount()-1))

	// Update zoom points list
	e.zoomPointsList.Refresh()
}

// showSaveDialog shows a directory selection dialog for saving the recording
func (e *Editor) showSaveDialog() {
	// Create save dialog
	folderDialog := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, e.window)
			return
		}

		if uri == nil {
			// User cancelled
			return
		}

		// Set save directory and save frames
		e.recorder.SetSaveDirectory(uri.Path())

		// Show progress dialog
		progressDialog := dialog.NewProgress("Exporting", "Saving frames...", e.window)
		progressDialog.Show()

		// Save frames in a goroutine
		go func() {
			err := e.recorder.SaveFramesToDisk()

			// Hide progress dialog
			progressDialog.Hide()

			// Show result
			if err != nil {
				dialog.ShowError(err, e.window)
			} else {
				dialog.ShowInformation("Export Complete",
					"Recording saved to:\n"+uri.Path(),
					e.window)
			}
		}()
	}, e.window)

	// Don't set filter on folder dialog - that causes an error
	folderDialog.Show()
}
