package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/prosamik/productDemo/pkg/screen"
)

// Editor represents the recording editor window
type Editor struct {
	parent          *App
	recorder        *screen.Recorder
	window          fyne.Window
	canvas          *canvas.Image
	slider          *widget.Slider
	playBtn         *widget.Button
	speedSelect     *widget.Select
	isPlaying       bool
	currentFrame    int
	frameLabel      *widget.Label
	zoomPoints      []screen.ZoomPoint
	zoomPointsList  *widget.List
	playbackSpeed   float64
	showCrosshair   bool
	crosshairColor  color.RGBA
	crosshairLength int
	crosshairWidth  int
}

// NewEditor creates a new editor window
func NewEditor(parent *App, recorder *screen.Recorder) *Editor {
	e := &Editor{
		parent:          parent,
		recorder:        recorder,
		isPlaying:       false,
		currentFrame:    0,
		zoomPoints:      recorder.GetZoomPoints(),
		playbackSpeed:   1.0,
		showCrosshair:   true,
		crosshairColor:  color.RGBA{0, 120, 255, 255}, // Blue by default
		crosshairLength: 20,
		crosshairWidth:  2,
	}

	e.createWindow()
	return e
}

// Show displays the editor window
func (e *Editor) Show() {
	e.window.Show()
	e.updateCanvas()
}

// createWindow creates the editor window
func (e *Editor) createWindow() {
	// Create window with dark theme look
	e.window = e.parent.fyneApp.NewWindow("ScreenVivid")
	e.window.Resize(fyne.NewSize(1200, 800))

	// Create canvas for video preview (centered at top)
	e.canvas = canvas.NewImageFromImage(nil)
	e.canvas.FillMode = canvas.ImageFillContain
	e.canvas.SetMinSize(fyne.NewSize(800, 500))

	// Force initial frame display
	if e.recorder.GetFrameCount() > 0 {
		initialFrame := e.recorder.GetFrame(0)
		if initialFrame != nil {
			e.canvas.Image = initialFrame
		}
	}

	// Create timeline slider
	frameCount := e.recorder.GetFrameCount()
	e.slider = widget.NewSlider(0, float64(frameCount-1))
	e.slider.Step = 1
	e.slider.OnChanged = func(value float64) {
		e.currentFrame = int(value)
		e.updateCanvas()
		e.updateFrameLabel()
	}

	// Create timestamp labels for timeline
	e.frameLabel = widget.NewLabel("00:00 / 00:00")
	timelineLabels := container.NewHBox(
		widget.NewLabel("0"),
		layout.NewSpacer(),
		e.frameLabel,
		layout.NewSpacer(),
		widget.NewLabel(fmt.Sprintf("%d", frameCount)),
	)
	e.updateFrameLabel()

	// Timeline zoom buttons - add them directly to the timeline panel
	zoomInBtn := widget.NewButtonWithIcon("Add Zoom In Here", theme.ZoomInIcon(), func() {
		// Get the mouse position at the current frame
		mouseX, mouseY := e.recorder.GetMousePositionForFrame(e.currentFrame)
		// Add zoom-in point at current time with cursor position
		e.addZoomPoint(mouseX, mouseY, 2.0, screen.ZoomIn)
	})

	zoomOutBtn := widget.NewButtonWithIcon("Add Zoom Out Here", theme.ZoomOutIcon(), func() {
		// Get the mouse position at the current frame
		mouseX, mouseY := e.recorder.GetMousePositionForFrame(e.currentFrame)
		// Add zoom-out point at current time
		e.addZoomPoint(mouseX, mouseY, 1.0, screen.ZoomOut)
	})

	// Create timeline zoom controls in a container
	timelineZoomControls := container.NewHBox(
		zoomInBtn,
		zoomOutBtn,
	)

	// Create zoom controls in a sidebar panel (now more minimal)
	zoomControlPanel := e.createZoomControlPanel()

	// Create playback controls
	playbackControls := e.createPlaybackControls()

	// Create main timeline panel with zoom controls
	timelinePanel := container.NewVBox(
		container.NewPadded(e.slider),
		timelineLabels,
		timelineZoomControls,
	)

	// Create clickable overlay to get cursor position for zoom
	canvasTapArea := widget.NewButton("", nil)
	canvasTapArea.Importance = widget.LowImportance
	canvasTapArea.Hidden = true // Make it invisible but clickable

	// Set tap handler for canvas area to track exact cursor position for zoom points
	canvasTapArea.OnTapped = func() {
		// Get the mouse position at the current frame
		mouseX, mouseY := e.recorder.GetMousePositionForFrame(e.currentFrame)
		e.showAddZoomDialog(mouseX, mouseY)
	}

	// Create main preview area with canvas
	previewArea := container.NewStack(
		e.canvas,
		canvasTapArea,
	)

	// Arrange UI with preview at top, controls at bottom, zoom options on top-left
	mainContent := container.NewBorder(
		// Top: Video preview
		container.NewPadded(previewArea),
		// Bottom: Timeline and controls
		container.NewVBox(
			widget.NewSeparator(),
			playbackControls,
			timelinePanel,
		),
		// Right: Nothing (removed sidebar to maximize video space)
		nil,
		// Left: Compact zoom controls now in collapsible panel
		container.NewPadded(zoomControlPanel),
		// Center: Nothing (filled by Border layout)
		nil,
	)

	// Set window content
	e.window.SetContent(mainContent)

	// Update canvas to show initial frame
	e.updateCanvas()
}

// createPlaybackControls creates the video playback control buttons
func (e *Editor) createPlaybackControls() fyne.CanvasObject {
	// Play/pause button
	e.playBtn = widget.NewButtonWithIcon("", theme.MediaPlayIcon(), func() {
		if e.isPlaying {
			e.isPlaying = false
			e.playBtn.SetIcon(theme.MediaPlayIcon())
		} else {
			e.isPlaying = true
			e.playBtn.SetIcon(theme.MediaPauseIcon())
			go e.playback()
		}
	})

	// Jump buttons
	prevFrameBtn := widget.NewButtonWithIcon("", theme.MediaSkipPreviousIcon(), func() {
		if e.currentFrame > 0 {
			e.currentFrame--
			e.slider.Value = float64(e.currentFrame)
			e.updateCanvas()
			e.updateFrameLabel()
		}
	})

	nextFrameBtn := widget.NewButtonWithIcon("", theme.MediaSkipNextIcon(), func() {
		if e.currentFrame < e.recorder.GetFrameCount()-1 {
			e.currentFrame++
			e.slider.Value = float64(e.currentFrame)
			e.updateCanvas()
			e.updateFrameLabel()
		}
	})

	// Create playback speed selector
	e.speedSelect = widget.NewSelect([]string{"0.25x", "0.5x", "1.0x", "2.0x", "4.0x"}, func(speed string) {
		switch speed {
		case "0.25x":
			e.playbackSpeed = 0.25
		case "0.5x":
			e.playbackSpeed = 0.5
		case "1.0x":
			e.playbackSpeed = 1.0
		case "2.0x":
			e.playbackSpeed = 2.0
		case "4.0x":
			e.playbackSpeed = 4.0
		}
	})
	e.speedSelect.SetSelected("1.0x")

	// Arrange controls in a horizontal layout
	return container.NewHBox(
		prevFrameBtn,
		e.playBtn,
		nextFrameBtn,
		widget.NewLabel("Speed:"),
		e.speedSelect,
		layout.NewSpacer(),
		widget.NewButtonWithIcon("Export", theme.DocumentSaveIcon(), func() {
			e.parent.showExportDialog()
		}),
	)
}

// createZoomControlPanel creates the zoom control sidebar (now more compact)
func (e *Editor) createZoomControlPanel() fyne.CanvasObject {
	// Zoom controls header
	header := widget.NewLabelWithStyle("Crosshair Options", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	// Show/hide crosshair
	crosshairCheck := widget.NewCheck("Show Crosshair", func(checked bool) {
		e.showCrosshair = checked
		e.updateCanvas() // Refresh the canvas to show/hide crosshair
	})
	crosshairCheck.Checked = e.showCrosshair

	// Crosshair color options in a more compact layout
	colorLabel := widget.NewLabel("Color:")
	colorOptions := []string{"Blue", "Red", "Green", "Yellow", "White"}
	colorSelect := widget.NewSelect(colorOptions, func(selected string) {
		switch selected {
		case "Blue":
			e.crosshairColor = color.RGBA{0, 120, 255, 255}
		case "Red":
			e.crosshairColor = color.RGBA{255, 0, 0, 255}
		case "Green":
			e.crosshairColor = color.RGBA{0, 200, 0, 255}
		case "Yellow":
			e.crosshairColor = color.RGBA{255, 255, 0, 255}
		case "White":
			e.crosshairColor = color.RGBA{255, 255, 255, 255}
		}
		e.updateCanvas() // Refresh with new color
	})
	colorSelect.SetSelected("Blue")

	// Crosshair size adjustment
	sizeLabel := widget.NewLabel("Size:")
	sizeSlider := widget.NewSlider(10, 50)
	sizeSlider.Step = 5
	sizeSlider.Value = float64(e.crosshairLength)
	sizeSlider.OnChanged = func(value float64) {
		e.crosshairLength = int(value)
		e.updateCanvas() // Refresh with new size
	}

	// Thickness adjustment
	thicknessLabel := widget.NewLabel("Thickness:")
	thicknessSlider := widget.NewSlider(1, 5)
	thicknessSlider.Step = 1
	thicknessSlider.Value = float64(e.crosshairWidth)
	thicknessSlider.OnChanged = func(value float64) {
		e.crosshairWidth = int(value)
		e.updateCanvas() // Refresh with new thickness
	}

	// Zoom points list
	e.zoomPointsList = widget.NewList(
		func() int {
			return len(e.zoomPoints)
		},
		func() fyne.CanvasObject {
			return container.NewHBox(
				widget.NewIcon(theme.ZoomInIcon()),
				widget.NewLabel("00:00"),
				widget.NewCheck("", nil),
				widget.NewButtonWithIcon("", theme.NavigateNextIcon(), nil),
			)
		},
		func(id widget.ListItemID, item fyne.CanvasObject) {
			if id >= len(e.zoomPoints) {
				return
			}

			box := item.(*fyne.Container)
			point := e.zoomPoints[id]

			// Set zoom type icon
			typeIcon := box.Objects[0].(*widget.Icon)
			if point.ZoomType == screen.ZoomIn {
				typeIcon.SetResource(theme.ZoomInIcon())
			} else {
				typeIcon.SetResource(theme.ZoomOutIcon())
			}

			// Set timestamp
			timeLabel := box.Objects[1].(*widget.Label)
			seconds := float64(point.Frame) / 30.0 // assuming 30fps
			minutes := int(seconds) / 60
			remainingSeconds := int(seconds) % 60
			timeLabel.SetText(fmt.Sprintf("%d:%02d", minutes, remainingSeconds))

			// Set enabled checkbox
			check := box.Objects[2].(*widget.Check)
			check.Checked = point.ShouldZoom
			check.OnChanged = func(checked bool) {
				e.zoomPoints[id].ShouldZoom = checked
				e.recorder.UpdateZoomPoint(id, checked)
				e.updateCanvas()
			}

			// Set jump to frame button
			jumpBtn := box.Objects[3].(*widget.Button)
			jumpBtn.OnTapped = func() {
				e.currentFrame = point.Frame
				e.slider.Value = float64(point.Frame)
				e.updateCanvas()
				e.updateFrameLabel()
			}
		},
	)

	// Put all zoom controls in a collapsible panel for better space usage
	return container.NewVBox(
		header,
		widget.NewSeparator(),
		crosshairCheck,
		container.NewHBox(colorLabel, colorSelect),
		container.NewHBox(sizeLabel, sizeSlider),
		container.NewHBox(thicknessLabel, thicknessSlider),
		widget.NewSeparator(),
		widget.NewLabelWithStyle("Zoom Points", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		container.NewVScroll(e.zoomPointsList),
	)
}

// showAddZoomDialog displays a dialog to add a zoom point at the specific coordinates
func (e *Editor) showAddZoomDialog(x, y int) {
	// Check if this frame already has a zoom point
	for _, zp := range e.zoomPoints {
		if zp.Frame == e.currentFrame {
			dialog.ShowInformation("Already Exists",
				"This frame already has a zoom point. Please choose another frame.",
				e.window)
			return
		}
	}

	// Create radio buttons for zoom type
	zoomTypeRadio := widget.NewRadioGroup([]string{"Zoom In", "Zoom Out"}, nil)
	zoomTypeRadio.SetSelected("Zoom In")

	// Create zoom factor slider
	zoomFactorSlider := widget.NewSlider(1.0, 4.0)
	zoomFactorSlider.Step = 0.1
	zoomFactorSlider.Value = 2.0
	zoomFactorLabel := widget.NewLabel("2.0x")
	zoomFactorSlider.OnChanged = func(value float64) {
		zoomFactorLabel.SetText(fmt.Sprintf("%.1fx", value))
	}

	// Display coordinates
	coordsLabel := widget.NewLabel(fmt.Sprintf("Position: X=%d, Y=%d (cursor position)", x, y))

	// Create form
	formItems := []*widget.FormItem{
		widget.NewFormItem("Target", coordsLabel),
		widget.NewFormItem("Type", zoomTypeRadio),
		widget.NewFormItem("Zoom Factor", container.NewBorder(nil, nil, nil, zoomFactorLabel, zoomFactorSlider)),
	}

	form := widget.NewForm(formItems...)

	// Create dialog
	addDialog := dialog.NewCustom("Add Zoom Point", "Cancel", form, e.window)
	addDialog.SetButtons([]fyne.CanvasObject{
		widget.NewButton("Cancel", func() {
			addDialog.Hide()
		}),
		widget.NewButton("Add", func() {
			// Determine zoom type
			zoomType := screen.ZoomIn
			if zoomTypeRadio.Selected == "Zoom Out" {
				zoomType = screen.ZoomOut
			}

			// Add zoom point
			e.addZoomPoint(x, y, zoomFactorSlider.Value, zoomType)

			addDialog.Hide()
		}),
	})

	addDialog.Show()
}

// addZoomPoint adds a new zoom point at the specified position
func (e *Editor) addZoomPoint(x, y int, zoomFactor float64, zoomType screen.ZoomType) {
	// Create new zoom point
	newPoint := screen.ZoomPoint{
		X:            x,
		Y:            y,
		Frame:        e.currentFrame,
		ShouldZoom:   true,
		ZoomDuration: 30, // 1 second at 30fps
		ZoomFactor:   zoomFactor,
		ZoomType:     zoomType,
	}

	// Add to recorder
	e.recorder.ZoomPoints = append(e.recorder.ZoomPoints, newPoint)
	e.zoomPoints = e.recorder.GetZoomPoints()
	sortZoomPoints(e.zoomPoints) // Sort by frame number
	e.zoomPointsList.Refresh()
	e.updateCanvas()
}

// updateCanvas updates the canvas with the current frame and zoom effects
func (e *Editor) updateCanvas() {
	if e.currentFrame < 0 || e.currentFrame >= e.recorder.GetFrameCount() {
		return
	}

	// Get the current frame
	frame := e.recorder.GetFrame(e.currentFrame)
	if frame == nil {
		return
	}

	// By default we're zoomed out (normal view)
	zoomFactor := 1.0
	zoomCenterX := e.recorder.Bounds.Dx() / 2
	zoomCenterY := e.recorder.Bounds.Dy() / 2
	activeZoomPoint := false

	// Find the last zoom-in point before current frame and next zoom-out point
	var activeZoomIn *screen.ZoomPoint = nil
	var nextZoomOut *screen.ZoomPoint = nil

	for i := range e.zoomPoints {
		zp := e.zoomPoints[i]
		if !zp.ShouldZoom {
			continue
		}

		if zp.Frame <= e.currentFrame {
			if zp.ZoomType == screen.ZoomIn {
				// Keep track of the most recent zoom-in
				if activeZoomIn == nil || zp.Frame > activeZoomIn.Frame {
					activeZoomIn = &e.zoomPoints[i]
				}
			} else if zp.ZoomType == screen.ZoomOut {
				// If we find a zoom-out after our active zoom-in, deactivate the zoom-in
				if activeZoomIn != nil && zp.Frame > activeZoomIn.Frame {
					activeZoomIn = nil
				}
			}
		} else if zp.ZoomType == screen.ZoomOut {
			// Track the next zoom-out point
			if nextZoomOut == nil || zp.Frame < nextZoomOut.Frame {
				nextZoomOut = &e.zoomPoints[i]
			}
		}
	}

	// Apply zoom based on active zoom-in point
	var processedImg = frame

	if activeZoomIn != nil {
		activeZoomPoint = true
		zoomCenterX = activeZoomIn.X
		zoomCenterY = activeZoomIn.Y

		// Calculate zoom factor based on transition state
		framesSinceZoomIn := e.currentFrame - activeZoomIn.Frame

		if framesSinceZoomIn < activeZoomIn.ZoomDuration {
			// Transitioning into zoom
			progress := float64(framesSinceZoomIn) / float64(activeZoomIn.ZoomDuration)
			easedProgress := screen.EaseInOutQuad(progress)
			zoomFactor = 1.0 + (activeZoomIn.ZoomFactor-1.0)*easedProgress
		} else {
			// Hold the zoom at full factor
			zoomFactor = activeZoomIn.ZoomFactor

			// If approaching a zoom-out point, transition out
			if nextZoomOut != nil {
				framesUntilZoomOut := nextZoomOut.Frame - e.currentFrame
				if framesUntilZoomOut < nextZoomOut.ZoomDuration {
					// Transition out
					progress := 1.0 - (float64(framesUntilZoomOut) / float64(nextZoomOut.ZoomDuration))
					easedProgress := screen.EaseInOutQuad(progress)
					zoomFactor = activeZoomIn.ZoomFactor - (activeZoomIn.ZoomFactor-1.0)*easedProgress
				}
			}
		}
	}

	// Apply the calculated zoom
	if zoomFactor > 1.01 {
		processedImg = e.recorder.ApplyStaticZoom(frame, zoomCenterX, zoomCenterY, zoomFactor)

		// Draw crosshair at zoom center if enabled and we have an active zoom
		if activeZoomPoint && e.showCrosshair {
			// Create a temporary image to draw on
			bounds := processedImg.Bounds()
			rgba := image.NewRGBA(bounds)
			draw.Draw(rgba, bounds, processedImg, bounds.Min, draw.Src)

			// Draw crosshair lines with user-selected properties
			lineWidth := e.crosshairWidth
			lineLength := e.crosshairLength

			// Horizontal line
			for y := zoomCenterY - lineWidth/2; y < zoomCenterY+lineWidth/2; y++ {
				for x := zoomCenterX - lineLength; x < zoomCenterX+lineLength; x++ {
					if x >= 0 && x < bounds.Max.X && y >= 0 && y < bounds.Max.Y {
						rgba.Set(x, y, e.crosshairColor)
					}
				}
			}

			// Vertical line
			for x := zoomCenterX - lineWidth/2; x < zoomCenterX+lineWidth/2; x++ {
				for y := zoomCenterY - lineLength; y < zoomCenterY+lineLength; y++ {
					if x >= 0 && x < bounds.Max.X && y >= 0 && y < bounds.Max.Y {
						rgba.Set(x, y, e.crosshairColor)
					}
				}
			}

			// Use the new image with crosshair
			processedImg = rgba
		}
	}

	// Update canvas with the processed image
	e.canvas.Image = processedImg
	canvas.Refresh(e.canvas)
}

// updateFrameLabel updates the frame counter and time label
func (e *Editor) updateFrameLabel() {
	frameCount := e.recorder.GetFrameCount()
	if frameCount == 0 {
		e.frameLabel.SetText("00:00 / 00:00")
		return
	}

	// Calculate current timestamp (assuming 30fps)
	currSeconds := float64(e.currentFrame) / 30.0
	currMinutes := int(currSeconds) / 60
	currRemainingSeconds := int(currSeconds) % 60

	// Calculate total duration
	totalSeconds := float64(frameCount-1) / 30.0
	totalMinutes := int(totalSeconds) / 60
	totalRemainingSeconds := int(totalSeconds) % 60

	e.frameLabel.SetText(fmt.Sprintf("%d:%02d / %d:%02d",
		currMinutes, currRemainingSeconds,
		totalMinutes, totalRemainingSeconds))
}

// playback plays back the recording
func (e *Editor) playback() {
	frameCount := e.recorder.GetFrameCount()

	// Get timestamps from recorder if available
	timestamps := e.recorder.GetFrameTimestamps()
	useTimestamps := len(timestamps) == frameCount

	if useTimestamps {
		// Use actual recorded timestamps for more accurate playback
		for e.isPlaying && e.currentFrame < frameCount-1 {
			nextFrame := e.currentFrame + 1

			// Calculate real-time delay between frames
			currentTS := timestamps[e.currentFrame]
			nextTS := timestamps[nextFrame]
			frameDuration := nextTS.Sub(currentTS)

			// Apply playback speed
			playbackDelay := time.Duration(float64(frameDuration) / e.playbackSpeed)

			// Sleep to maintain correct playback speed
			time.Sleep(playbackDelay)

			// Move to next frame
			e.currentFrame = nextFrame

			// Update UI on main thread
			e.window.Canvas().Refresh(e.slider)
			e.slider.SetValue(float64(e.currentFrame))
			e.updateCanvas()
			e.updateFrameLabel()
		}
	} else {
		// Fallback to simple timing if no timestamps
		for e.isPlaying && e.currentFrame < frameCount-1 {
			// Fixed frame duration
			frameDuration := time.Duration(33.0/e.playbackSpeed) * time.Millisecond

			// Sleep to maintain correct playback speed
			time.Sleep(frameDuration)

			// Move to next frame
			e.currentFrame++

			// Update UI on main thread
			e.window.Canvas().Refresh(e.slider)
			e.slider.SetValue(float64(e.currentFrame))
			e.updateCanvas()
			e.updateFrameLabel()
		}
	}

	// If we've reached the end
	if e.currentFrame >= frameCount-1 {
		e.isPlaying = false
		e.playBtn.SetIcon(theme.MediaPlayIcon())
	}
}

// Helper function to sort zoom points by frame number
func sortZoomPoints(points []screen.ZoomPoint) {
	// Simple insertion sort
	for i := 1; i < len(points); i++ {
		j := i
		for j > 0 && points[j-1].Frame > points[j].Frame {
			points[j-1], points[j] = points[j], points[j-1]
			j--
		}
	}
}
