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
	parent               *App
	recorder             *screen.Recorder
	window               fyne.Window
	canvas               *canvas.Image
	cursorCanvas         *canvas.Image
	previewContainer     *fyne.Container
	slider               *widget.Slider
	timelineMarkers      *fyne.Container
	playBtn              *widget.Button
	speedSelect          *widget.Select
	isPlaying            bool
	currentFrame         int
	frameLabel           *widget.Label
	zoomPoints           []screen.ZoomPoint
	zoomPointsList       *widget.List
	playbackSpeed        float64
	showCrosshair        bool
	crosshairColor       color.RGBA
	crosshairLength      int
	crosshairWidth       int
	defaultZoomDuration  int
	defaultEaseInFrames  int
	defaultEaseOutFrames int
}

// NewEditor creates a new editor window
func NewEditor(parent *App, recorder *screen.Recorder) *Editor {
	e := &Editor{
		parent:               parent,
		recorder:             recorder,
		isPlaying:            false,
		currentFrame:         0,
		zoomPoints:           recorder.GetZoomPoints(),
		playbackSpeed:        1.0,
		showCrosshair:        true,
		crosshairColor:       color.RGBA{0, 120, 255, 255}, // Blue by default
		crosshairLength:      20,
		crosshairWidth:       2,
		defaultZoomDuration:  30, // 1 second at 30fps
		defaultEaseInFrames:  10, // 1/3 of duration
		defaultEaseOutFrames: 10, // 1/3 of duration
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
	e.window.Resize(fyne.NewSize(1400, 900))

	// Create main preview canvas (centered)
	e.canvas = canvas.NewImageFromImage(nil)
	e.canvas.FillMode = canvas.ImageFillContain
	e.canvas.SetMinSize(fyne.NewSize(900, 500))

	// Force initial frame display
	if e.recorder.GetFrameCount() > 0 {
		initialFrame := e.recorder.GetFrame(0)
		if initialFrame != nil {
			e.canvas.Image = initialFrame
		}
	}

	// Create timeline slider with blue track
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

	// Timeline zoom markers - visual representation of zoom points
	e.timelineMarkers = container.NewHBox()

	// Create zoom timing controls
	zoomTimingControls := e.createZoomTimingControls()

	// Timeline zoom buttons styled to match the screenshots
	zoomInBtn := widget.NewButtonWithIcon("Add Zoom In Here", theme.ZoomInIcon(), func() {
		// Get the mouse position at the current frame
		mouseX, mouseY := e.recorder.GetMousePositionForFrame(e.currentFrame)
		// Add zoom-in point at current time with cursor position
		e.addZoomPoint(mouseX, mouseY, 2.0, screen.ZoomIn)
	})
	zoomInBtn.Importance = widget.HighImportance // Make it blue like in the screenshot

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

	// Create main timeline panel with zoom controls and markers
	timelinePanel := container.NewVBox(
		container.NewPadded(e.slider),
		timelineLabels,
		e.timelineMarkers, // Visual markers for zoom points
		timelineZoomControls,
	)

	// Create clickable overlay for zoom positioning
	canvasTapArea := widget.NewButton("", nil)
	canvasTapArea.Importance = widget.LowImportance
	canvasTapArea.Hidden = true // Make it invisible but clickable

	// Set tap handler for canvas area to track cursor position
	canvasTapArea.OnTapped = func() {
		// Get the mouse position at the current frame
		mouseX, mouseY := e.recorder.GetMousePositionForFrame(e.currentFrame)
		e.showAddZoomDialog(mouseX, mouseY)
	}

	// Create playback controls
	playbackControls := e.createPlaybackControls()

	// Create main video preview area
	previewArea := container.NewStack(
		e.canvas,
		canvasTapArea,
	)

	// Create controls panel for the right side (similar to the second screenshot)
	controlsContent := container.NewVBox(
		widget.NewLabelWithStyle("Zoom Control", fyne.TextAlignCenter, fyne.TextStyle{Bold: true}),
		container.NewVBox(
			container.NewHBox(
				widget.NewLabel("Scale:"),
				widget.NewSlider(1.0, 3.0),
			),
			zoomTimingControls,
		),
		widget.NewSeparator(),
		e.createCrosshairPanel(),
		layout.NewSpacer(),
		widget.NewButtonWithIcon("Export", theme.DocumentSaveIcon(), func() {
			e.parent.showExportDialog()
		}),
	)

	// Right panel with controls in a card-like container
	rightPanel := container.NewVBox(
		container.NewVBox(
			controlsContent,
		),
	)

	// Create a split container with main content and right panel
	splitContent := container.NewHSplit(
		// Left: Main content (preview and timeline)
		container.NewBorder(
			nil, // Top: nothing
			container.NewVBox( // Bottom: playback & timeline
				widget.NewSeparator(),
				playbackControls,
				widget.NewSeparator(),
				timelinePanel,
			),
			nil, nil, // Left/Right: nothing
			container.NewCenter(previewArea), // Center: preview
		),
		// Right: Controls panel
		rightPanel,
	)
	splitContent.Offset = 0.75 // More space for the video

	// Set window content
	e.window.SetContent(splitContent)

	// Update canvas to show initial frame
	e.updateCanvas()

	// Update timeline markers
	e.updateTimelineMarkers()
}

// createPlaybackControls creates a sleek modern playback control bar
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
	)
}

// createZoomTimingControls creates controls for zoom speed and easing to match screenshot
func (e *Editor) createZoomTimingControls() fyne.CanvasObject {
	// Zoom duration slider
	durationLabel := widget.NewLabel("Default Zoom Duration:")
	durationSlider := widget.NewSlider(15, 90)
	durationSlider.Step = 5
	durationSlider.Value = float64(e.defaultZoomDuration)
	durationValue := widget.NewLabel(fmt.Sprintf("%d frames", e.defaultZoomDuration))
	durationSlider.OnChanged = func(value float64) {
		e.defaultZoomDuration = int(value)
		durationValue.SetText(fmt.Sprintf("%d frames", e.defaultZoomDuration))
	}

	// Ease-in timing slider
	easeInLabel := widget.NewLabel("Ease-In Time:")
	easeInSlider := widget.NewSlider(5, 45)
	easeInSlider.Step = 5
	easeInSlider.Value = float64(e.defaultEaseInFrames)
	easeInValue := widget.NewLabel(fmt.Sprintf("%d frames", e.defaultEaseInFrames))
	easeInSlider.OnChanged = func(value float64) {
		e.defaultEaseInFrames = int(value)
		easeInValue.SetText(fmt.Sprintf("%d frames", e.defaultEaseInFrames))
	}

	// Ease-out timing slider
	easeOutLabel := widget.NewLabel("Ease-Out Time:")
	easeOutSlider := widget.NewSlider(5, 45)
	easeOutSlider.Step = 5
	easeOutSlider.Value = float64(e.defaultEaseOutFrames)
	easeOutValue := widget.NewLabel(fmt.Sprintf("%d frames", e.defaultEaseOutFrames))
	easeOutSlider.OnChanged = func(value float64) {
		e.defaultEaseOutFrames = int(value)
		easeOutValue.SetText(fmt.Sprintf("%d frames", e.defaultEaseOutFrames))
	}

	// Create timing controls in a compact layout
	return container.NewVBox(
		container.NewHBox(
			durationLabel,
			durationSlider,
			durationValue,
		),
		container.NewHBox(
			easeInLabel,
			easeInSlider,
			easeInValue,
		),
		container.NewHBox(
			easeOutLabel,
			easeOutSlider,
			easeOutValue,
		),
	)
}

// createCrosshairPanel creates a panel with crosshair customization options
func (e *Editor) createCrosshairPanel() fyne.CanvasObject {
	// Header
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

	// Put crosshair controls in a compact panel
	return container.NewVBox(
		header,
		crosshairCheck,
		container.NewHBox(colorLabel, colorSelect),
		container.NewHBox(sizeLabel, sizeSlider),
		container.NewHBox(thicknessLabel, thicknessSlider),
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
		ZoomDuration: e.defaultZoomDuration,
		ZoomFactor:   zoomFactor,
		ZoomType:     zoomType,
	}

	// Add to recorder
	e.recorder.ZoomPoints = append(e.recorder.ZoomPoints, newPoint)
	e.zoomPoints = e.recorder.GetZoomPoints()
	sortZoomPoints(e.zoomPoints) // Sort by frame number
	e.zoomPointsList.Refresh()
	e.updateCanvas()
	e.updateTimelineMarkers()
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

	// Get current mouse position and draw a highlight
	mouseX, mouseY := e.recorder.GetMousePositionForFrame(e.currentFrame)

	// Draw cursor indicator
	cursorColor := color.RGBA{255, 0, 0, 255}
	cursorSize := 10

	// Check if the image is RGBA, if not convert it
	rgbaImg, ok := processedImg.(*image.RGBA)
	if !ok {
		// Convert to RGBA
		bounds := processedImg.Bounds()
		rgbaImg = image.NewRGBA(bounds)
		draw.Draw(rgbaImg, bounds, processedImg, bounds.Min, draw.Src)
	}

	// Draw a small circle for the cursor position
	for y := mouseY - cursorSize; y <= mouseY+cursorSize; y++ {
		for x := mouseX - cursorSize; x <= mouseX+cursorSize; x++ {
			// Check if point is within cursor circle and image bounds
			if (x-mouseX)*(x-mouseX)+(y-mouseY)*(y-mouseY) <= cursorSize*cursorSize {
				// Draw only the outline
				if (x-mouseX)*(x-mouseX)+(y-mouseY)*(y-mouseY) >= (cursorSize-2)*(cursorSize-2) {
					if x >= 0 && x < rgbaImg.Bounds().Max.X && y >= 0 && y < rgbaImg.Bounds().Max.Y {
						rgbaImg.Set(x, y, cursorColor)
					}
				}
			}
		}
	}

	// Update canvas with the processed image
	e.canvas.Image = rgbaImg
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

// updateTimelineMarkers updates the visual markers on the timeline
func (e *Editor) updateTimelineMarkers() {
	// Clear existing markers
	e.timelineMarkers.Objects = nil

	// Get frame count for scaling
	frameCount := float64(e.recorder.GetFrameCount())
	if frameCount <= 1 {
		return
	}

	// Create a marker background
	markerBg := canvas.NewRectangle(color.RGBA{40, 40, 40, 255})
	markerBg.SetMinSize(fyne.NewSize(float32(e.slider.Size().Width), 20))
	e.timelineMarkers.Add(markerBg)

	// Add markers for each zoom point
	for _, zp := range e.zoomPoints {
		if !zp.ShouldZoom {
			continue
		}

		// Calculate position
		position := float32(float64(zp.Frame) / frameCount * float64(e.slider.Size().Width))

		// Create marker
		var markerColor color.RGBA
		if zp.ZoomType == screen.ZoomIn {
			markerColor = color.RGBA{0, 200, 0, 255} // Green for zoom in
		} else {
			markerColor = color.RGBA{200, 0, 0, 255} // Red for zoom out
		}

		marker := canvas.NewRectangle(markerColor)
		marker.SetMinSize(fyne.NewSize(3, 20))
		marker.Move(fyne.NewPos(position, 0))

		e.timelineMarkers.Add(marker)
	}

	canvas.Refresh(e.timelineMarkers)
}
