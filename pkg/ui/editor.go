package ui

import (
	"fmt"
	"strconv"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/prosamik/productDemo/pkg/screen"
)

// Editor represents the recording editor window
type Editor struct {
	parent         *App
	recorder       *screen.Recorder
	window         fyne.Window
	canvas         *canvas.Image
	slider         *widget.Slider
	playBtn        *widget.Button
	speedSelect    *widget.Select
	isPlaying      bool
	currentFrame   int
	frameLabel     *widget.Label
	zoomPoints     []screen.ZoomPoint
	zoomPointsList *widget.List
	playbackSpeed  float64
}

// NewEditor creates a new editor window
func NewEditor(parent *App, recorder *screen.Recorder) *Editor {
	e := &Editor{
		parent:        parent,
		recorder:      recorder,
		isPlaying:     false,
		currentFrame:  0,
		zoomPoints:    recorder.GetZoomPoints(),
		playbackSpeed: 1.0,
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
	// Create window
	e.window = e.parent.fyneApp.NewWindow("Video Editor")
	e.window.Resize(fyne.NewSize(1200, 800))

	// Create canvas for video preview
	e.canvas = canvas.NewImageFromImage(nil)
	e.canvas.FillMode = canvas.ImageFillContain
	e.canvas.SetMinSize(fyne.NewSize(800, 600))

	// Force initial frame display
	if e.recorder.GetFrameCount() > 0 {
		initialFrame := e.recorder.GetFrame(0)
		if initialFrame != nil {
			e.canvas.Image = initialFrame
		}
	}

	// Create slider for timeline
	frameCount := e.recorder.GetFrameCount()
	e.slider = widget.NewSlider(0, float64(frameCount-1))
	e.slider.Step = 1
	e.slider.OnChanged = func(value float64) {
		e.currentFrame = int(value)
		e.updateCanvas()
		e.updateFrameLabel()
	}

	// Create frame label
	e.frameLabel = widget.NewLabel("Time: 0:00 / 0:00")
	e.updateFrameLabel()

	// Create playback control buttons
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

	// Create export button
	exportBtn := widget.NewButton("Export Video", func() {
		e.parent.showExportDialog()
	})

	// Create playback controls
	playbackControls := container.NewHBox(
		prevFrameBtn,
		e.playBtn,
		nextFrameBtn,
		widget.NewLabel("Speed:"),
		e.speedSelect,
	)

	// Create timeline bar
	timelineBar := container.NewBorder(
		nil, nil,
		e.frameLabel,
		exportBtn,
		e.slider,
	)

	// Create zoom point management section
	zoomHeader := widget.NewLabelWithStyle("Zoom Effects", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	// Create list of zoom points
	e.zoomPointsList = widget.NewList(
		func() int {
			return len(e.zoomPoints)
		},
		func() fyne.CanvasObject {
			return container.NewHBox(
				widget.NewLabel("Type:"),
				widget.NewLabel("-----"),
				widget.NewLabel("At:"),
				widget.NewLabel("00:00"),
				widget.NewCheck("Enabled", nil),
				widget.NewButton("Go", nil),
				widget.NewButton("Edit", nil),
			)
		},
		func(id widget.ListItemID, item fyne.CanvasObject) {
			if id >= len(e.zoomPoints) {
				return
			}

			box := item.(*fyne.Container)
			point := e.zoomPoints[id]

			// Set zoom type
			typeLabel := box.Objects[1].(*widget.Label)
			if point.ZoomType == screen.ZoomIn {
				typeLabel.SetText("ZOOM IN")
			} else {
				typeLabel.SetText("ZOOM OUT")
			}

			// Set time code
			timeLabel := box.Objects[3].(*widget.Label)
			seconds := float64(point.Frame) / 30.0 // assuming 30fps
			minutes := int(seconds) / 60
			remainingSeconds := int(seconds) % 60
			timeLabel.SetText(fmt.Sprintf("%d:%02d", minutes, remainingSeconds))

			// Set zoom checkbox
			check := box.Objects[4].(*widget.Check)
			check.Checked = point.ShouldZoom
			check.OnChanged = func(checked bool) {
				e.zoomPoints[id].ShouldZoom = checked
				e.recorder.UpdateZoomPoint(id, checked)
				e.updateCanvas()
			}

			// Set jump to frame button
			jumpBtn := box.Objects[5].(*widget.Button)
			jumpBtn.OnTapped = func() {
				e.currentFrame = point.Frame
				e.slider.Value = float64(point.Frame)
				e.updateCanvas()
				e.updateFrameLabel()
			}

			// Set edit button
			editBtn := box.Objects[6].(*widget.Button)
			editBtn.OnTapped = func() {
				e.showZoomEditDialog(id)
			}
		},
	)

	// Create zoom point action buttons
	addZoomInBtn := widget.NewButton("Add Zoom IN at Current Position", func() {
		// Check if this frame already has a zoom point
		for _, zp := range e.zoomPoints {
			if zp.Frame == e.currentFrame {
				dialog.ShowInformation("Already Exists",
					"This frame already has a zoom point. Edit the existing one instead.",
					e.window)
				return
			}
		}

		// Add new zoom point
		newPoint := screen.ZoomPoint{
			X:            e.recorder.Bounds.Dx() / 2,
			Y:            e.recorder.Bounds.Dy() / 2,
			Frame:        e.currentFrame,
			ShouldZoom:   true,
			ZoomDuration: 30, // 1 second transition at 30fps
			ZoomFactor:   2.0,
			ZoomType:     screen.ZoomIn,
		}

		// Add to recorder
		e.recorder.ZoomPoints = append(e.recorder.ZoomPoints, newPoint)
		e.zoomPoints = e.recorder.GetZoomPoints()
		sortZoomPoints(e.zoomPoints) // Sort by frame number
		e.zoomPointsList.Refresh()
		e.updateCanvas()
	})

	addZoomOutBtn := widget.NewButton("Add Zoom OUT at Current Position", func() {
		// Check if this frame already has a zoom point
		for _, zp := range e.zoomPoints {
			if zp.Frame == e.currentFrame {
				dialog.ShowInformation("Already Exists",
					"This frame already has a zoom point. Edit the existing one instead.",
					e.window)
				return
			}
		}

		// Add new zoom point
		newPoint := screen.ZoomPoint{
			X:            e.recorder.Bounds.Dx() / 2,
			Y:            e.recorder.Bounds.Dy() / 2,
			Frame:        e.currentFrame,
			ShouldZoom:   true,
			ZoomDuration: 30, // 1 second transition at 30fps
			ZoomFactor:   1.0,
			ZoomType:     screen.ZoomOut,
		}

		// Add to recorder
		e.recorder.ZoomPoints = append(e.recorder.ZoomPoints, newPoint)
		e.zoomPoints = e.recorder.GetZoomPoints()
		sortZoomPoints(e.zoomPoints) // Sort by frame number
		e.zoomPointsList.Refresh()
		e.updateCanvas()
	})

	// Add help text
	helpText := widget.NewLabel("Add zoom points to create dynamic camera movements in your video.\nZoom IN creates a close-up effect, while Zoom OUT returns to normal view.")
	helpText.Wrapping = fyne.TextWrapWord

	// Create zoom management area
	zoomControls := container.NewVBox(
		addZoomInBtn,
		addZoomOutBtn,
	)

	zoomManagement := container.NewBorder(
		container.NewVBox(
			zoomHeader,
			helpText,
			widget.NewSeparator(),
			zoomControls,
		),
		nil,
		nil,
		nil,
		e.zoomPointsList,
	)

	// Create video preview section with controls
	videoPreview := container.NewVBox(
		container.NewPadded(e.canvas),
		widget.NewSeparator(),
		playbackControls,
		timelineBar,
	)

	// Create a split container
	split := container.NewHSplit(
		videoPreview,
		zoomManagement,
	)
	split.Offset = 0.7 // 70% for the preview, 30% for zoom management

	// Set the window content
	e.window.SetContent(split)

	// Update canvas to show initial frame
	e.updateCanvas()
}

// updateCanvas updates the canvas with the current frame
func (e *Editor) updateCanvas() {
	if e.currentFrame < 0 || e.currentFrame >= e.recorder.GetFrameCount() {
		return
	}

	// Get the current frame
	frame := e.recorder.GetFrame(e.currentFrame)
	if frame == nil {
		return
	}

	// Calculate active zoom factor for current frame using easing
	zoomFactor := 1.0
	zoomCenterX := e.recorder.Bounds.Dx() / 2
	zoomCenterY := e.recorder.Bounds.Dy() / 2

	// First find the relevant zoom points (before current frame)
	var activeZoomIn *screen.ZoomPoint = nil
	var activeZoomOut *screen.ZoomPoint = nil
	var nextZoomPoint *screen.ZoomPoint = nil

	// Find active zoom in and zoom out points
	for i := range e.zoomPoints {
		zp := e.zoomPoints[i]
		if !zp.ShouldZoom {
			continue
		}

		// Find active zoom points (before current frame)
		if zp.Frame <= e.currentFrame {
			if zp.ZoomType == screen.ZoomIn {
				// If we found a newer zoom in point, use it
				if activeZoomIn == nil || zp.Frame > activeZoomIn.Frame {
					activeZoomIn = &e.zoomPoints[i]
				}
			} else if zp.ZoomType == screen.ZoomOut {
				// If we found a newer zoom out point, use it
				if activeZoomOut == nil || zp.Frame > activeZoomOut.Frame {
					activeZoomOut = &e.zoomPoints[i]
				}
			}
		} else {
			// This is a future zoom point
			if nextZoomPoint == nil || zp.Frame < nextZoomPoint.Frame {
				nextZoomPoint = &e.zoomPoints[i]
			}
		}
	}

	// Apply zoom based on active zoom points and transitions
	var processedImg = frame

	// Determine final zoom state
	if activeZoomIn != nil && (activeZoomOut == nil || activeZoomIn.Frame > activeZoomOut.Frame) {
		// We're in a zoomed state - either static or transitioning

		zoomCenterX = activeZoomIn.X
		zoomCenterY = activeZoomIn.Y

		// Check if we're in transition period
		framesSinceZoomIn := e.currentFrame - activeZoomIn.Frame

		if framesSinceZoomIn < activeZoomIn.ZoomDuration {
			// We're still in the zoom-in transition - apply easing
			progress := float64(framesSinceZoomIn) / float64(activeZoomIn.ZoomDuration)
			easedProgress := screen.EaseInOutQuad(progress)
			zoomFactor = 1.0 + (activeZoomIn.ZoomFactor-1.0)*easedProgress
		} else {
			// We're at full zoom
			zoomFactor = activeZoomIn.ZoomFactor

			// Check if we're approaching next zoom point and need to transition
			if nextZoomPoint != nil && nextZoomPoint.ZoomType == screen.ZoomOut {
				// Calculate distance to next zoom out point
				framesUntilZoomOut := nextZoomPoint.Frame - e.currentFrame

				// If we're within the transition period to the next zoom out
				if framesUntilZoomOut < nextZoomPoint.ZoomDuration {
					// Apply reversed transition
					progress := 1.0 - (float64(framesUntilZoomOut) / float64(nextZoomPoint.ZoomDuration))
					easedProgress := screen.EaseInOutQuad(progress)
					zoomFactor = activeZoomIn.ZoomFactor - (activeZoomIn.ZoomFactor-1.0)*easedProgress
				}
			}
		}
	}

	// Apply the calculated zoom
	if zoomFactor > 1.01 {
		processedImg = e.recorder.ApplyStaticZoom(frame, zoomCenterX, zoomCenterY, zoomFactor)
	}

	// Update canvas with the processed image
	e.canvas.Image = processedImg
	canvas.Refresh(e.canvas)
}

// updateFrameLabel updates the frame counter and time label
func (e *Editor) updateFrameLabel() {
	frameCount := e.recorder.GetFrameCount()
	if frameCount == 0 {
		e.frameLabel.SetText("Time: 0:00 / 0:00")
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

	e.frameLabel.SetText(fmt.Sprintf("Time: %d:%02d / %d:%02d (Frame: %d)",
		currMinutes, currRemainingSeconds,
		totalMinutes, totalRemainingSeconds,
		e.currentFrame))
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

			// Update UI
			e.slider.Value = float64(e.currentFrame)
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

			// Update UI
			e.slider.Value = float64(e.currentFrame)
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

// showZoomEditDialog displays a dialog to edit zoom point properties
func (e *Editor) showZoomEditDialog(pointIndex int) {
	if pointIndex < 0 || pointIndex >= len(e.zoomPoints) {
		return
	}

	point := e.zoomPoints[pointIndex]

	// Create form elements
	zoomFactorSlider := widget.NewSlider(1.0, 4.0)
	zoomFactorSlider.Step = 0.1
	zoomFactorSlider.Value = point.ZoomFactor
	zoomFactorLabel := widget.NewLabel(fmt.Sprintf("%.1fx", point.ZoomFactor))
	zoomFactorSlider.OnChanged = func(value float64) {
		zoomFactorLabel.SetText(fmt.Sprintf("%.1fx", value))
	}

	// Create zoom type selection
	zoomTypeSelect := widget.NewSelect([]string{"Zoom In", "Zoom Out"}, nil)
	if point.ZoomType == screen.ZoomIn {
		zoomTypeSelect.SetSelected("Zoom In")
	} else {
		zoomTypeSelect.SetSelected("Zoom Out")
	}

	xPosEntry := widget.NewEntry()
	xPosEntry.SetText(strconv.Itoa(point.X))

	yPosEntry := widget.NewEntry()
	yPosEntry.SetText(strconv.Itoa(point.Y))

	// Create form items
	formItems := []*widget.FormItem{
		widget.NewFormItem("Zoom Type", zoomTypeSelect),
		widget.NewFormItem("Zoom Factor", container.NewBorder(nil, nil, nil, zoomFactorLabel, zoomFactorSlider)),
		widget.NewFormItem("X Position", xPosEntry),
		widget.NewFormItem("Y Position", yPosEntry),
	}

	// Create the form
	form := widget.NewForm(formItems...)

	// Show dialog
	dialog := dialog.NewCustom("Edit Zoom Point", "Cancel", form, e.window)
	dialog.SetButtons([]fyne.CanvasObject{
		widget.NewButton("Cancel", func() {
			dialog.Hide()
		}),
		widget.NewButton("Apply", func() {
			// Parse values
			factor := zoomFactorSlider.Value

			zoomType := screen.ZoomIn
			if zoomTypeSelect.Selected == "Zoom Out" {
				zoomType = screen.ZoomOut
			}

			x, err := strconv.Atoi(xPosEntry.Text)
			if err != nil {
				x = point.X
			}

			y, err := strconv.Atoi(yPosEntry.Text)
			if err != nil {
				y = point.Y
			}

			// Update zoom point
			e.zoomPoints[pointIndex].ZoomFactor = factor
			e.zoomPoints[pointIndex].ZoomType = zoomType
			e.zoomPoints[pointIndex].X = x
			e.zoomPoints[pointIndex].Y = y

			// Update in recorder too
			e.recorder.ZoomPoints[pointIndex] = e.zoomPoints[pointIndex]

			// Update display
			e.zoomPointsList.Refresh()
			e.updateCanvas()

			dialog.Hide()
		}),
	})

	dialog.Resize(fyne.NewSize(400, 300))
	dialog.Show()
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
