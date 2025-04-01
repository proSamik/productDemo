package screen

import (
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/go-vgo/robotgo"
	"github.com/kbinani/screenshot"
	xdraw "golang.org/x/image/draw"
)

// VideoExportSettings represents settings for video export
type VideoExportSettings struct {
	Format string // Format (mp4, mov, avi)
	Codec  string // Codec (h264, vp9, hevc)
	Width  int    // Output width
	Height int    // Output height
	Fps    int    // Frames per second
}

// ZoomType represents different types of zoom points
type ZoomType int

const (
	ZoomIn ZoomType = iota
	ZoomOut
)

// ZoomPoint represents a point in the recording where zoom effect should be applied
type ZoomPoint struct {
	// X coordinate of the zoom point
	X int
	// Y coordinate of the zoom point
	Y int
	// Frame number where the zoom point occurs
	Frame int
	// Whether this zoom point should be used
	ShouldZoom bool
	// Duration of the zoom effect in frames
	ZoomDuration int
	// Zoom factor (1.0 = no zoom, 2.0 = 2x zoom)
	ZoomFactor float64
	// Type of zoom (in or out)
	ZoomType ZoomType
}

// Recorder handles screen recording and mouse tracking
type Recorder struct {
	// Frame rate in milliseconds
	FrameRate int
	// Capture bounds
	Bounds image.Rectangle
	// Channel for sending captured images
	ImageChan chan image.Image
	// Stop channel to halt recording
	StopChan chan bool
	// Whether the recorder is running
	IsRunning bool
	// Directory to save recordings
	SaveDir string
	// Current recording frames
	Frames []image.Image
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
	// Mouse positions for each frame
	MousePositions []image.Point
	// Current zoom state
	CurrentZoom struct {
		// Is zooming active
		Active bool
		// Target X position
		TargetX int
		// Target Y position
		TargetY int
		// Current zoom factor (1.0 = no zoom)
		Factor float64
		// Target zoom factor
		TargetFactor float64
		// Frames left in zoom transition
		FramesLeft int
		// Total frames in zoom transition
		TotalFrames int
		// Zoom in or zoom out
		ZoomingIn bool
	}
	// Last used video export settings
	LastExportSettings VideoExportSettings
	// Lock for recording
	lock sync.RWMutex
	// Screen dimensions
	screenWidth, screenHeight int
	// Frame timestamps
	frameTimestamps []time.Time
	// Frame interval
	frameInterval time.Duration
	// Start time
	startTime time.Time
}

// NewRecorder creates a new screen recorder with the given frame rate
func NewRecorder(frameRate int) *Recorder {
	// Get primary display bounds
	bounds := screenshot.GetDisplayBounds(0)

	// Get initial mouse position
	x, y := robotgo.GetMousePos()

	return &Recorder{
		FrameRate:      frameRate,
		Bounds:         bounds,
		ImageChan:      make(chan image.Image, 10),
		StopChan:       make(chan bool),
		IsRunning:      false,
		SaveDir:        "", // Default empty, will be set by UI
		Frames:         make([]image.Image, 0),
		ZoomPoints:     make([]ZoomPoint, 0),
		MousePositions: make([]image.Point, 0),
		FrameCount:     0,
		ClickDetected:  false,
		PrevMouseX:     x,
		PrevMouseY:     y,
		PrevMouseDown:  false,
		LastExportSettings: VideoExportSettings{
			Format: "mp4",
			Codec:  "h264",
			Width:  1920,
			Height: 1080,
			Fps:    30,
		},
		screenWidth:     bounds.Dx(),
		screenHeight:    bounds.Dy(),
		frameTimestamps: make([]time.Time, 0),
		frameInterval:   time.Duration(frameRate) * time.Millisecond,
		startTime:       time.Now(),
	}
}

// SetSaveDirectory sets the directory to save recordings
func (r *Recorder) SetSaveDirectory(dir string) {
	r.SaveDir = dir
}

// Start begins the screen recording process
func (r *Recorder) Start() {
	// Acquire lock to prevent concurrent access
	r.lock.Lock()

	// Check if already running
	if r.IsRunning {
		r.lock.Unlock()
		return
	}

	// Reset recording state
	r.IsRunning = true
	r.Frames = make([]image.Image, 0)
	r.ZoomPoints = make([]ZoomPoint, 0)
	r.MousePositions = make([]image.Point, 0)
	r.FrameCount = 0

	// Initialize zoom state
	r.CurrentZoom.Active = false
	r.CurrentZoom.Factor = 1.0
	r.CurrentZoom.TargetFactor = 1.0

	// Create a stop channel each time we start
	r.StopChan = make(chan bool, 1)

	// Release lock before starting goroutines
	r.lock.Unlock()

	// Start capture loop
	go r.captureLoop()
}

// captureLoop continuously captures the screen
func (r *Recorder) captureLoop() {
	ticker := time.NewTicker(time.Duration(r.FrameRate) * time.Millisecond)
	defer ticker.Stop()

	// Record the start time for accurate timestamps
	r.lock.Lock()
	r.startTime = time.Now()
	r.lock.Unlock()

	for {
		select {
		case <-r.StopChan:
			fmt.Println("Capture loop received stop signal")
			return
		case <-ticker.C:
			// Check if we're still running
			r.lock.Lock()
			isRunning := r.IsRunning
			r.lock.Unlock()

			if !isRunning {
				fmt.Println("Capture loop detected IsRunning=false")
				return
			}

			// Capture screen
			img, err := screenshot.CaptureRect(r.Bounds)
			if err != nil {
				fmt.Printf("Error capturing screen: %v\n", err)
				continue
			}

			// Get current mouse position
			mouseX, mouseY := robotgo.GetMousePos()

			// Capture the current timestamp
			frameTime := time.Now()

			// Store frame, timestamp, and mouse position - need to lock
			r.lock.Lock()
			r.Frames = append(r.Frames, img)
			r.frameTimestamps = append(r.frameTimestamps, frameTime)
			r.MousePositions = append(r.MousePositions, image.Point{X: mouseX, Y: mouseY})
			r.FrameCount++
			r.lock.Unlock()

			// Send image to channel - use non-blocking send to avoid slowdowns if UI isn't ready
			select {
			case r.ImageChan <- img:
				// Sent successfully
			default:
				// Channel full, skip frame
			}
		}
	}
}

// StartZoomTransition begins a smooth zoom transition to the target point
func (r *Recorder) StartZoomTransition(x, y int, targetZoom float64, frames int) {
	r.lock.Lock()
	defer r.lock.Unlock()

	r.CurrentZoom.Active = true
	r.CurrentZoom.TargetX = x
	r.CurrentZoom.TargetY = y
	r.CurrentZoom.TargetFactor = targetZoom
	r.CurrentZoom.TotalFrames = frames
	r.CurrentZoom.FramesLeft = frames
	r.CurrentZoom.ZoomingIn = targetZoom > r.CurrentZoom.Factor
}

// UpdateZoomTransition updates the current zoom transition state
func (r *Recorder) UpdateZoomTransition() {
	r.lock.Lock()
	defer r.lock.Unlock()

	if !r.CurrentZoom.Active || r.CurrentZoom.FramesLeft <= 0 {
		return
	}

	// Check if we should start zooming out
	for _, zp := range r.ZoomPoints {
		// If this is a zoom point and we've passed it by the zoom duration,
		// start zooming out
		if zp.ShouldZoom && zp.Frame+zp.ZoomDuration == r.FrameCount {
			// Release lock before calling StartZoomTransition to avoid deadlock
			r.lock.Unlock()
			r.StartZoomTransition(zp.X, zp.Y, 1.0, 30) // Zoom back out to normal
			r.lock.Lock()                              // Reacquire lock
			return
		}
	}

	// Update zoom factor with easing
	progress := 1.0 - float64(r.CurrentZoom.FramesLeft)/float64(r.CurrentZoom.TotalFrames)

	// Apply ease-in-out effect: accelerate in, decelerate out
	easedProgress := EaseInOutQuad(progress)

	if r.CurrentZoom.ZoomingIn {
		// Zoom in
		startFactor := 1.0
		r.CurrentZoom.Factor = startFactor + (r.CurrentZoom.TargetFactor-startFactor)*easedProgress
	} else {
		// Zoom out
		startFactor := r.CurrentZoom.TargetFactor + (1.0-r.CurrentZoom.TargetFactor)*(1.0-progress)
		r.CurrentZoom.Factor = startFactor + (1.0-startFactor)*easedProgress
	}

	r.CurrentZoom.FramesLeft--

	// If we've reached the end of the transition
	if r.CurrentZoom.FramesLeft <= 0 {
		r.CurrentZoom.Factor = r.CurrentZoom.TargetFactor

		// If we've zoomed back to 1.0, turn off zoom
		if r.CurrentZoom.TargetFactor == 1.0 {
			r.CurrentZoom.Active = false
		}
	}
}

// EaseInOutQuad provides a smooth easing curve for animations
func EaseInOutQuad(t float64) float64 {
	if t < 0.5 {
		return 2.0 * t * t
	}
	return -1.0 + (4.0-2.0*t)*t
}

// detectMouseClicks monitors mouse clicks by detecting movement and state
func (r *Recorder) detectMouseClicks() {
	clickCooldown := time.Duration(500) * time.Millisecond
	lastClickTime := time.Now().Add(-clickCooldown)
	ticker := time.NewTicker(16 * time.Millisecond) // ~60Hz sampling rate
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			// Check if still running
			r.lock.Lock()
			isRunning := r.IsRunning
			r.lock.Unlock()

			if !isRunning {
				fmt.Println("Mouse tracking loop detected IsRunning=false")
				return
			}

			// Get current mouse position
			mouseX, mouseY := robotgo.GetMousePos()

			r.lock.Lock()
			prevX, prevY := r.PrevMouseX, r.PrevMouseY
			prevDown := r.PrevMouseDown
			r.lock.Unlock()

			// Use a more passive approach for detecting clicks
			// Check if mouse has moved significantly from last position
			mouseMoved := (mouseX != prevX || mouseY != prevY)

			// If no movement for a while (potential click) and we're not in cooldown
			mouseStill := !mouseMoved && time.Since(lastClickTime) > clickCooldown

			if mouseStill && !prevDown {
				// Mark this as a potential click
				r.lock.Lock()
				r.LastClickX = mouseX
				r.LastClickY = mouseY
				r.ClickDetected = true
				r.PrevMouseDown = true // Mark as "clicked" to prevent multiple triggers
				r.lock.Unlock()

				lastClickTime = time.Now()
			} else if mouseMoved {
				// Reset click state when mouse moves
				r.lock.Lock()
				r.PrevMouseDown = false
				r.lock.Unlock()
			}

			// Update previous position
			r.lock.Lock()
			r.PrevMouseX = mouseX
			r.PrevMouseY = mouseY
			r.lock.Unlock()

		case <-r.StopChan:
			fmt.Println("Mouse tracking loop received stop signal")
			return
		}
	}
}

// Stop halts the screen recording
func (r *Recorder) Stop() {
	// First check if we're already stopped
	r.lock.Lock()
	if !r.IsRunning {
		r.lock.Unlock()
		return
	}

	// Mark as not running first, BEFORE sending stop signal
	r.IsRunning = false
	r.lock.Unlock()

	// Use non-blocking send with timeout to avoid deadlock
	select {
	case r.StopChan <- true:
		// Signal sent successfully
	case <-time.After(500 * time.Millisecond):
		// Timed out - the receiver might have already exited
		fmt.Println("Stop signal timed out - recording already stopped")
	}

	// Wait a moment for goroutines to finish
	time.Sleep(100 * time.Millisecond)

	// Now save frames if we have any
	r.lock.Lock()
	frameCount := len(r.Frames)
	r.lock.Unlock()

	if r.SaveDir != "" && frameCount > 0 {
		// Save in a background goroutine to avoid blocking UI
		go r.saveFrames()
	} else if frameCount == 0 {
		fmt.Println("No frames to save - skipping save operation")
	}
}

// saveFrames saves the captured frames to disk
func (r *Recorder) saveFrames() {
	// Acquire lock to safely access frames
	r.lock.Lock()

	// Don't save if there are no frames
	if len(r.Frames) == 0 {
		fmt.Println("No frames to save")
		r.lock.Unlock()
		return
	}

	// Make copies of frames and zoom points to allow releasing the lock early
	frames := make([]image.Image, len(r.Frames))
	copy(frames, r.Frames)

	zoomPoints := make([]ZoomPoint, len(r.ZoomPoints))
	copy(zoomPoints, r.ZoomPoints)

	// Release lock after copying data
	r.lock.Unlock()

	// Create timestamp for folder name
	timestamp := time.Now().Format("2006-01-02_15-04-05")

	// Create folder
	frameDirPath := filepath.Join(r.SaveDir, "recording_"+timestamp)
	err := os.MkdirAll(frameDirPath, 0755)
	if err != nil {
		fmt.Println("Error creating directory:", err)
		return
	}

	// Save frames
	for i, img := range frames {
		// Create file
		filePath := filepath.Join(frameDirPath, fmt.Sprintf("frame_%05d.png", i))
		file, err := os.Create(filePath)
		if err != nil {
			fmt.Println("Error creating file:", err)
			continue
		}

		// Encode as PNG
		err = png.Encode(file, img)
		file.Close()
		if err != nil {
			fmt.Println("Error encoding image:", err)
		}
	}

	// Save zoom points
	pointsPath := filepath.Join(frameDirPath, "zoom_points.txt")
	pointsFile, err := os.Create(pointsPath)
	if err != nil {
		fmt.Println("Error creating zoom points file:", err)
		return
	}

	// Write zoom points
	for _, point := range zoomPoints {
		frameStr := fmt.Sprintf("%d", point.Frame)
		clickStr := "0"
		if point.ShouldZoom {
			clickStr = "1"
		}
		line := fmt.Sprintf("%s,%d,%d,%s,%d,%.2f,%d\n",
			frameStr, point.X, point.Y, clickStr, point.ZoomDuration, point.ZoomFactor, point.ZoomType)
		pointsFile.WriteString(line)
	}
	pointsFile.Close()

	fmt.Printf("Saved %d frames and %d zoom points to %s\n", len(frames), len(zoomPoints), frameDirPath)
}

// ExportVideo exports the recorded frames to a video file
func (r *Recorder) ExportVideo(outputPath string, settings VideoExportSettings) error {
	// Create a temporary directory for frames
	tempDir, err := os.MkdirTemp("", "video_export")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir) // Clean up temp directory

	// Get timestamps to calculate actual frame timing
	timestamps := r.GetFrameTimestamps()

	// Create a metadata file for ffmpeg to control timing
	timecodePath := filepath.Join(tempDir, "timecodes.txt")
	timecodeFile, err := os.Create(timecodePath)
	if err != nil {
		return err
	}

	// Calculate frame durations
	var totalDuration float64 = 0
	baseTime := timestamps[0]

	// Save frames to temp directory with proper zoom effects
	for i := range r.Frames {
		// Get the current frame
		img := r.Frames[i]

		// Calculate timestamp for this frame (in seconds since start)
		var timestamp float64
		if i < len(timestamps) {
			timestamp = timestamps[i].Sub(baseTime).Seconds()
		} else {
			// Fallback: use target frame rate
			timestamp = float64(i) / float64(settings.Fps)
		}

		// Write timestamp to timecode file
		timecodeFile.WriteString(fmt.Sprintf("%f\n", timestamp))
		totalDuration = timestamp

		// Initialize zoom state
		zoomFactor := 1.0
		zoomCenterX := r.Bounds.Dx() / 2
		zoomCenterY := r.Bounds.Dy() / 2

		// Find active zoom-in point and next zoom-out point
		var activeZoomIn *ZoomPoint = nil
		var nextZoomOut *ZoomPoint = nil

		// Find the last active zoom-in and next zoom-out
		for j := range r.ZoomPoints {
			zp := r.ZoomPoints[j]
			if !zp.ShouldZoom {
				continue
			}

			if zp.Frame <= i {
				if zp.ZoomType == ZoomIn {
					// Keep track of most recent zoom-in
					if activeZoomIn == nil || zp.Frame > activeZoomIn.Frame {
						activeZoomIn = &r.ZoomPoints[j]
					}
				} else if zp.ZoomType == ZoomOut {
					// If we find a zoom-out after our active zoom-in, deactivate it
					if activeZoomIn != nil && zp.Frame > activeZoomIn.Frame {
						activeZoomIn = nil
					}
				}
			} else if zp.ZoomType == ZoomOut {
				// Track next zoom-out point
				if nextZoomOut == nil || zp.Frame < nextZoomOut.Frame {
					nextZoomOut = &r.ZoomPoints[j]
				}
			}
		}

		// Apply zoom based on active zoom-in point
		var processedImg = img

		if activeZoomIn != nil {
			zoomCenterX = activeZoomIn.X
			zoomCenterY = activeZoomIn.Y

			// Calculate zoom factor based on transition state
			framesSinceZoomIn := i - activeZoomIn.Frame

			if framesSinceZoomIn < activeZoomIn.ZoomDuration {
				// Transitioning into zoom
				progress := float64(framesSinceZoomIn) / float64(activeZoomIn.ZoomDuration)
				easedProgress := EaseInOutQuad(progress)
				zoomFactor = 1.0 + (activeZoomIn.ZoomFactor-1.0)*easedProgress
			} else {
				// Hold the zoom at full factor
				zoomFactor = activeZoomIn.ZoomFactor

				// If approaching a zoom-out point, transition out
				if nextZoomOut != nil {
					framesUntilZoomOut := nextZoomOut.Frame - i
					if framesUntilZoomOut < nextZoomOut.ZoomDuration {
						// Transition out
						progress := 1.0 - (float64(framesUntilZoomOut) / float64(nextZoomOut.ZoomDuration))
						easedProgress := EaseInOutQuad(progress)
						zoomFactor = activeZoomIn.ZoomFactor - (activeZoomIn.ZoomFactor-1.0)*easedProgress
					}
				}
			}
		}

		// Apply the calculated zoom
		if zoomFactor > 1.01 {
			processedImg = r.ApplyStaticZoom(img, zoomCenterX, zoomCenterY, zoomFactor)
		}

		// Create file
		filePath := filepath.Join(tempDir, fmt.Sprintf("frame_%05d.png", i))
		file, err := os.Create(filePath)
		if err != nil {
			return err
		}

		// Encode as PNG
		err = png.Encode(file, processedImg)
		file.Close()
		if err != nil {
			return err
		}
	}

	// Close the timecode file
	timecodeFile.Close()

	// Check if ffmpeg is installed
	_, err = exec.LookPath("ffmpeg")
	if err != nil {
		return fmt.Errorf("ffmpeg is not installed, please install it to export videos")
	}

	// Calculate actual FPS based on duration
	actualFrameCount := len(r.Frames)
	actualFPS := float64(actualFrameCount) / totalDuration

	// Only use timestamps if we have a reasonable frame rate
	useTimecodes := actualFPS > 1.0 && actualFPS < 120.0

	// Prepare ffmpeg command with improved quality settings
	framePattern := filepath.Join(tempDir, "frame_%05d.png")

	// Set codec based on format and codec selection
	codecFlag := "-c:v"
	codecValue := "libx264" // Default

	switch settings.Codec {
	case "h264":
		codecValue = "libx264"
	case "hevc":
		codecValue = "libx265"
	case "vp9":
		codecValue = "libvpx-vp9"
	}

	// Build command args with improved quality settings
	args := []string{}

	if useTimecodes {
		// Use timestamps for accurate timing
		args = append(args,
			"-r", fmt.Sprintf("%f", actualFPS),
			"-i", framePattern,
		)
	} else {
		// Fall back to constant frame rate
		args = append(args,
			"-framerate", strconv.Itoa(settings.Fps),
			"-i", framePattern,
		)
	}

	// Add video encoding options
	args = append(args,
		"-pix_fmt", "yuv420p", // Required for compatibility
		codecFlag, codecValue,
	)

	if useTimecodes {
		// Use the actual timestamps
		args = append(args, "-vsync", "vfr")
	} else {
		// Force constant frame rate
		args = append(args, "-r", strconv.Itoa(settings.Fps))
	}

	// Add resolution
	args = append(args, "-s", fmt.Sprintf("%dx%d", settings.Width, settings.Height))

	// Add format-specific options with better quality
	if settings.Codec == "h264" || settings.Codec == "hevc" {
		args = append(args,
			"-preset", "slow", // Better quality, slower encoding
			"-crf", "18", // Higher quality (lower is better, 18-28 is good range)
			"-profile:v", "high",
			"-level", "4.2",
			"-movflags", "+faststart", // Enable streaming
		)
	} else if settings.Codec == "vp9" {
		args = append(args,
			"-b:v", "0", // Use constant quality mode
			"-crf", "18", // High quality
			"-deadline", "good", // Better quality setting
		)
	}

	// Add output path
	args = append(args, "-y", outputPath)

	// Run ffmpeg
	cmd := exec.Command("ffmpeg", args...)

	// Capture output for error reporting
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("ffmpeg error: %v\nOutput: %s", err, string(output))
	}

	return nil
}

// GetZoomPoints returns the current zoom points for editing
func (r *Recorder) GetZoomPoints() []ZoomPoint {
	r.lock.Lock()
	defer r.lock.Unlock()

	result := make([]ZoomPoint, len(r.ZoomPoints))
	copy(result, r.ZoomPoints)
	return result
}

// UpdateZoomPoint updates whether a zoom point should have zoom effect
func (r *Recorder) UpdateZoomPoint(index int, shouldZoom bool) {
	if index >= 0 && index < len(r.ZoomPoints) {
		r.ZoomPoints[index].ShouldZoom = shouldZoom
	}
}

// GetFrameCount returns the number of frames captured
func (r *Recorder) GetFrameCount() int {
	r.lock.Lock()
	defer r.lock.Unlock()
	return len(r.Frames)
}

// GetFrame returns a specific frame
func (r *Recorder) GetFrame(index int) image.Image {
	if index >= 0 && index < len(r.Frames) {
		return r.Frames[index]
	}
	return nil
}

// GetZoomEffectFrame applies a zoom effect to the given frame at specified coordinates
func (r *Recorder) GetZoomEffectFrame(img image.Image, x, y int) image.Image {
	return r.applyCameraZoom(img)
}

// drawHighlight draws a circle around the mouse cursor (disabled)
func (r *Recorder) drawHighlight(img image.Image, x, y int) {
	// Function disabled - no longer tracking cursor
	return
}

// applyCameraZoom applies a camera-like zoom effect to the image
func (r *Recorder) applyCameraZoom(img image.Image) image.Image {
	if !r.CurrentZoom.Active {
		return img
	}

	return r.applyCameraZoomToFrame(img, r.CurrentZoom.TargetX, r.CurrentZoom.TargetY, r.CurrentZoom.Factor)
}

// applyCameraZoomToFrame applies a camera-like zoom effect centered on the given coordinates
func (r *Recorder) applyCameraZoomToFrame(img image.Image, centerX, centerY int, zoomFactor float64) image.Image {
	if zoomFactor <= 1.01 {
		// No significant zoom, skip processing
		return img
	}

	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()

	// Calculate the area to zoom
	zoomWidth := int(float64(width) / zoomFactor)
	zoomHeight := int(float64(height) / zoomFactor)

	// Calculate the top-left corner of the zoom area
	zoomX := centerX - zoomWidth/2
	zoomY := centerY - zoomHeight/2

	// Ensure zoom area is within bounds
	if zoomX < 0 {
		zoomX = 0
	}
	if zoomY < 0 {
		zoomY = 0
	}
	if zoomX+zoomWidth > width {
		zoomX = width - zoomWidth
	}
	if zoomY+zoomHeight > height {
		zoomY = height - zoomHeight
	}

	// Create a result image with the same dimensions as the original
	result := image.NewRGBA(bounds)

	// Resample the image (simplified bilinear interpolation)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			// Map destination coords to source coords
			srcX := zoomX + int(float64(x)*float64(zoomWidth)/float64(width))
			srcY := zoomY + int(float64(y)*float64(zoomHeight)/float64(height))

			// Get color from source
			c := img.At(srcX, srcY)

			// Set in result
			result.Set(x, y, c)
		}
	}

	return result
}

// GetLastExportSettings returns the last used export settings
func (r *Recorder) GetLastExportSettings() VideoExportSettings {
	return r.LastExportSettings
}

// SetExportSettings sets the video export settings
func (r *Recorder) SetExportSettings(settings VideoExportSettings) {
	r.LastExportSettings = settings
}

// GetFrameTimestamps returns the timestamps for each frame
func (r *Recorder) GetFrameTimestamps() []time.Time {
	r.lock.RLock()
	defer r.lock.RUnlock()

	timestamps := make([]time.Time, len(r.Frames))
	for i := range r.Frames {
		// If we have timestamp information
		if i < len(r.frameTimestamps) {
			timestamps[i] = r.frameTimestamps[i]
		} else {
			// Fallback: estimate based on start time and frame number
			frameDelay := time.Duration(r.frameInterval) * time.Millisecond
			timestamps[i] = r.startTime.Add(frameDelay * time.Duration(i))
		}
	}

	return timestamps
}

// ApplyStaticZoom applies a static zoom effect to an image
func (r *Recorder) ApplyStaticZoom(img image.Image, centerX, centerY int, zoomFactor float64) image.Image {
	// If no zoom needed or invalid parameters, return original image
	if zoomFactor <= 1.01 || img == nil {
		return img
	}

	// Get image bounds
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	// Calculate the size of the area to zoom in on
	zoomWidth := int(float64(width) / zoomFactor)
	zoomHeight := int(float64(height) / zoomFactor)

	// Calculate the top-left corner of the zoom area
	startX := centerX - zoomWidth/2
	startY := centerY - zoomHeight/2

	// Ensure we don't go out of bounds
	if startX < 0 {
		startX = 0
	}
	if startY < 0 {
		startY = 0
	}
	if startX+zoomWidth > width {
		startX = width - zoomWidth
	}
	if startY+zoomHeight > height {
		startY = height - zoomHeight
	}

	// Create a new RGBA image to hold the zoomed result
	result := image.NewRGBA(image.Rect(0, 0, width, height))

	// Create a draw operation to scale the selected area to the full size
	xdraw.ApproxBiLinear.Scale(
		result,
		result.Bounds(),
		img,
		image.Rect(startX, startY, startX+zoomWidth, startY+zoomHeight),
		draw.Over,
		nil,
	)

	return result
}

// GetMousePositionForFrame returns the mouse position at a specific frame
func (r *Recorder) GetMousePositionForFrame(frameIndex int) (int, int) {
	r.lock.RLock()
	defer r.lock.RUnlock()

	if frameIndex < 0 || frameIndex >= len(r.MousePositions) {
		// Return center of screen if out of bounds
		return r.Bounds.Dx() / 2, r.Bounds.Dy() / 2
	}

	pos := r.MousePositions[frameIndex]
	return pos.X, pos.Y
}
