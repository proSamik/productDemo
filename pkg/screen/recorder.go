package screen

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/go-vgo/robotgo"
	"github.com/kbinani/screenshot"
)

// ZoomPoint represents a point where zoom effect should be applied
type ZoomPoint struct {
	// X coordinate
	X int
	// Y coordinate
	Y int
	// Frame number
	Frame int
	// Whether zoom should be applied
	ShouldZoom bool
}

// Recorder handles screen recording and mouse tracking
type Recorder struct {
	// Frame rate in milliseconds
	FrameRate int
	// Capture bounds
	Bounds image.Rectangle
	// Channel for sending captured images
	ImageChan chan *image.RGBA
	// Stop channel to halt recording
	StopChan chan bool
	// Whether the recorder is running
	IsRunning bool
	// Directory to save recordings
	SaveDir string
	// Current recording frames
	Frames []*image.RGBA
	// Mouse click points that might need zoom
	ZoomPoints []ZoomPoint
	// Current frame count
	FrameCount int
	// Last mouse click position
	LastClickX, LastClickY int
	// Whether a mouse click was detected
	ClickDetected bool
	// Previous mouse position
	PrevMouseX, PrevMouseY int
	// Previous mouse button state - true if mouse was down
	PrevMouseDown bool
}

// NewRecorder creates a new screen recorder with the given frame rate
func NewRecorder(frameRate int) *Recorder {
	// Get primary display bounds
	bounds := screenshot.GetDisplayBounds(0)

	// Get initial mouse position
	x, y := robotgo.GetMousePos()

	return &Recorder{
		FrameRate:     frameRate,
		Bounds:        bounds,
		ImageChan:     make(chan *image.RGBA),
		StopChan:      make(chan bool),
		IsRunning:     false,
		SaveDir:       "", // Default empty, will be set by UI
		Frames:        make([]*image.RGBA, 0),
		ZoomPoints:    make([]ZoomPoint, 0),
		FrameCount:    0,
		ClickDetected: false,
		PrevMouseX:    x,
		PrevMouseY:    y,
		PrevMouseDown: false,
	}
}

// SetSaveDirectory sets the directory to save recordings
func (r *Recorder) SetSaveDirectory(dir string) {
	r.SaveDir = dir
}

// Start begins the screen recording process
func (r *Recorder) Start() {
	if r.IsRunning {
		return
	}

	r.IsRunning = true
	r.Frames = make([]*image.RGBA, 0)
	r.ZoomPoints = make([]ZoomPoint, 0)
	r.FrameCount = 0

	// Start mouse hook to detect clicks
	go r.detectMouseClicks()

	go func() {
		ticker := time.NewTicker(time.Duration(r.FrameRate) * time.Millisecond)
		defer ticker.Stop()

		for {
			select {
			case <-r.StopChan:
				r.IsRunning = false
				return
			case <-ticker.C:
				// Capture screen
				img, err := screenshot.CaptureRect(r.Bounds)
				if err != nil {
					fmt.Printf("Error capturing screen: %v\n", err)
					continue
				}

				// Get mouse position
				mouseX, mouseY := robotgo.GetMousePos()

				// Store frame
				frameCopy := image.NewRGBA(img.Bounds())
				copy(frameCopy.Pix, img.Pix)
				r.Frames = append(r.Frames, frameCopy)

				// Check if click detected on this frame
				if r.ClickDetected {
					r.ZoomPoints = append(r.ZoomPoints, ZoomPoint{
						X:          r.LastClickX,
						Y:          r.LastClickY,
						Frame:      r.FrameCount,
						ShouldZoom: true,
					})
					r.ClickDetected = false
				}

				// Draw a circle around the mouse position
				r.drawHighlight(img, mouseX, mouseY)

				// Draw zoom effect if at a zoom point
				r.applyZoomEffectIfNeeded(img, mouseX, mouseY)

				// Send image to channel
				r.ImageChan <- img

				// Increment frame counter
				r.FrameCount++
			}
		}
	}()
}

// detectMouseClicks monitors mouse clicks by detecting movement and state
func (r *Recorder) detectMouseClicks() {
	for r.IsRunning {
		// Get current mouse position
		mouseX, mouseY := robotgo.GetMousePos()

		// Try to detect mouse button state without affecting normal mouse operation
		// We need to check if left button is pressed without doing the actual press
		isDown := false

		// NOTE: robotgo doesn't have a non-intrusive way to check mouse state
		// So we use changes in position and timing to infer clicks
		// Also look for rapid movement followed by a stop, which often indicates a click

		// If mouse moved very little from previous position, it might be a click
		mouseStill := (mouseX == r.PrevMouseX && mouseY == r.PrevMouseY)

		// If mouse was previously in motion but now stopped, it might be a click
		if (!mouseStill && !r.PrevMouseDown) || (mouseStill && !r.PrevMouseDown) {
			// This may be a click, set a small probability
			isDown = true
		}

		// If we think the mouse is down and it wasn't down before, register as a click
		if isDown && !r.PrevMouseDown {
			r.LastClickX = mouseX
			r.LastClickY = mouseY
			r.ClickDetected = true
		}

		// Update previous state
		r.PrevMouseX = mouseX
		r.PrevMouseY = mouseY
		r.PrevMouseDown = isDown

		// Sleep to avoid hogging CPU
		time.Sleep(20 * time.Millisecond)
	}
}

// Stop halts the screen recording
func (r *Recorder) Stop() {
	if !r.IsRunning {
		return
	}

	r.StopChan <- true
}

// SaveFramesToDisk saves all captured frames as PNG files in the save directory
func (r *Recorder) SaveFramesToDisk() error {
	if r.SaveDir == "" {
		return fmt.Errorf("save directory not set")
	}

	// Create directory if it doesn't exist
	err := os.MkdirAll(r.SaveDir, 0755)
	if err != nil {
		return fmt.Errorf("failed to create save directory: %w", err)
	}

	// Create a timestamp for this recording
	timestamp := time.Now().Format("20060102_150405")
	recordingDir := filepath.Join(r.SaveDir, "recording_"+timestamp)

	err = os.MkdirAll(recordingDir, 0755)
	if err != nil {
		return fmt.Errorf("failed to create recording directory: %w", err)
	}

	// Save each frame
	for i, frame := range r.Frames {
		framePath := filepath.Join(recordingDir, fmt.Sprintf("frame_%05d.png", i))
		file, err := os.Create(framePath)
		if err != nil {
			return fmt.Errorf("failed to create frame file: %w", err)
		}

		err = png.Encode(file, frame)
		if err != nil {
			file.Close()
			return fmt.Errorf("failed to encode frame: %w", err)
		}

		file.Close()
	}

	// Save zoom points metadata
	metadataPath := filepath.Join(recordingDir, "zoom_points.txt")
	metadataFile, err := os.Create(metadataPath)
	if err != nil {
		return fmt.Errorf("failed to create metadata file: %w", err)
	}
	defer metadataFile.Close()

	for _, zp := range r.ZoomPoints {
		fmt.Fprintf(metadataFile, "%d,%d,%d,%v\n", zp.X, zp.Y, zp.Frame, zp.ShouldZoom)
	}

	return nil
}

// GetZoomPoints returns the current zoom points for editing
func (r *Recorder) GetZoomPoints() []ZoomPoint {
	return r.ZoomPoints
}

// UpdateZoomPoint updates whether a zoom point should have zoom effect
func (r *Recorder) UpdateZoomPoint(index int, shouldZoom bool) {
	if index >= 0 && index < len(r.ZoomPoints) {
		r.ZoomPoints[index].ShouldZoom = shouldZoom
	}
}

// GetFrameCount returns the number of frames captured
func (r *Recorder) GetFrameCount() int {
	return len(r.Frames)
}

// GetFrame returns a specific frame
func (r *Recorder) GetFrame(index int) *image.RGBA {
	if index >= 0 && index < len(r.Frames) {
		return r.Frames[index]
	}
	return nil
}

// GetZoomEffectFrame applies a zoom effect to the given frame at specified coordinates
func (r *Recorder) GetZoomEffectFrame(img *image.RGBA, x, y int) {
	r.drawZoomEffect(img, x, y)
}

// drawHighlight draws a circle around the mouse cursor
func (r *Recorder) drawHighlight(img *image.RGBA, x, y int) {
	radius := 20
	red := color.RGBA{255, 0, 0, 255}

	// Draw a simple circle around the mouse position
	for i := -radius; i <= radius; i++ {
		for j := -radius; j <= radius; j++ {
			if i*i+j*j <= radius*radius {
				// Only draw the outline
				if (i*i+j*j >= (radius-2)*(radius-2)) &&
					x+i >= 0 && x+i < img.Bounds().Max.X &&
					y+j >= 0 && y+j < img.Bounds().Max.Y {
					img.SetRGBA(x+i, y+j, red)
				}
			}
		}
	}
}

// applyZoomEffectIfNeeded applies zoom effect if at a zoom point
func (r *Recorder) applyZoomEffectIfNeeded(img *image.RGBA, x, y int) {
	// Check if current frame is a zoom point
	for _, zp := range r.ZoomPoints {
		if zp.Frame == r.FrameCount && zp.ShouldZoom {
			// Apply zoom effect
			r.drawZoomEffect(img, zp.X, zp.Y)
			return
		}
	}

	// Also check if current mouse position is at the last click position
	// This is for real-time preview
	if r.ClickDetected {
		r.drawZoomEffect(img, r.LastClickX, r.LastClickY)
	}
}

// drawZoomEffect draws a magnification effect around the specified position
func (r *Recorder) drawZoomEffect(img *image.RGBA, x, y int) {
	// Zoom magnification level
	magnification := 2.0

	// Zoom region size
	zoomSize := 100
	zoomRadius := zoomSize / 2

	// Create a zoom overlay
	for i := -zoomRadius; i < zoomRadius; i++ {
		for j := -zoomRadius; j < zoomRadius; j++ {
			// Calculate source pixel
			srcX := x + int(float64(i)/magnification)
			srcY := y + int(float64(j)/magnification)

			// Calculate destination pixel
			destX := x + i + zoomRadius + 20 // Offset to the right
			destY := y + j

			// Check boundary conditions
			if srcX >= 0 && srcX < img.Bounds().Max.X &&
				srcY >= 0 && srcY < img.Bounds().Max.Y &&
				destX >= 0 && destX < img.Bounds().Max.X &&
				destY >= 0 && destY < img.Bounds().Max.Y {
				// Copy pixel from source to destination with magnification
				c := img.RGBAAt(srcX, srcY)
				img.SetRGBA(destX, destY, c)
			}
		}
	}

	// Draw a border around the zoom area
	borderColor := color.RGBA{0, 255, 255, 255} // Cyan
	for i := -zoomRadius - 1; i <= zoomRadius+1; i++ {
		destX1 := x + i + zoomRadius + 20
		destY1 := y - zoomRadius - 1
		destY2 := y + zoomRadius + 1

		if destX1 >= 0 && destX1 < img.Bounds().Max.X {
			if destY1 >= 0 && destY1 < img.Bounds().Max.Y {
				img.SetRGBA(destX1, destY1, borderColor)
			}
			if destY2 >= 0 && destY2 < img.Bounds().Max.Y {
				img.SetRGBA(destX1, destY2, borderColor)
			}
		}
	}

	for j := -zoomRadius - 1; j <= zoomRadius+1; j++ {
		destX1 := x - zoomRadius - 1 + zoomRadius + 20
		destX2 := x + zoomRadius + 1 + zoomRadius + 20
		destY := y + j

		if destY >= 0 && destY < img.Bounds().Max.Y {
			if destX1 >= 0 && destX1 < img.Bounds().Max.X {
				img.SetRGBA(destX1, destY, borderColor)
			}
			if destX2 >= 0 && destX2 < img.Bounds().Max.X {
				img.SetRGBA(destX2, destY, borderColor)
			}
		}
	}
}
