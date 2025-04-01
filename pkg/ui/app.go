package ui

import (
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/widget"
	"github.com/prosamik/productDemo/pkg/screen"
)

// App represents the main application window
type App struct {
	// The Fyne application
	fyneApp fyne.App
	// The main window
	window fyne.Window
	// The screen recorder
	recorder *screen.Recorder
	// Recording status
	isRecording bool
	// Editor window
	editor *Editor
}

// NewApp creates a new UI application
func NewApp() *App {
	return &App{
		// Use a unique ID for the app to fix preferences error
		fyneApp:     app.NewWithID("com.prosamik.productDemo"),
		isRecording: false,
	}
}

// Run starts the UI application
func (a *App) Run() {
	a.window = a.fyneApp.NewWindow("Screen Recorder")
	a.window.Resize(fyne.NewSize(800, 600))

	// Set up the UI
	a.setupUI()

	// Set up close handler
	a.window.SetOnClosed(func() {
		if a.recorder != nil && a.isRecording {
			a.recorder.Stop()
			time.Sleep(100 * time.Millisecond) // Give recorder time to clean up
		}
	})

	// Show and run the application
	a.window.ShowAndRun()
}

// setupUI creates and configures the UI components
func (a *App) setupUI() {
	// Create canvas to display screen capture
	img := canvas.NewImageFromImage(nil)
	img.FillMode = canvas.ImageFillStretch

	// Create buttons with forward declarations
	var recordBtn *widget.Button

	// Create export button (initially disabled)
	exportBtn := widget.NewButton("Edit Recording", func() {
		a.showEditor()
	})
	exportBtn.Disable() // Disable until recording is stopped

	// Create start/stop button
	recordBtn = widget.NewButton("Start Recording", func() {
		if a.isRecording {
			// Stop recording
			a.recorder.Stop()
			a.isRecording = false
			recordBtn.SetText("Start Recording")
			exportBtn.Enable() // Enable export when stopped
		} else {
			// First time? Ask for save directory
			if a.recorder == nil || a.recorder.SaveDir == "" {
				a.promptForSaveDirectory(func() {
					a.startRecording(img, recordBtn, exportBtn)
				})
			} else {
				a.startRecording(img, recordBtn, exportBtn)
			}
		}
	})

	// Create button container
	buttonContainer := container.NewHBox(
		recordBtn,
		exportBtn,
	)

	// Layout content with buttons at bottom
	content := container.NewBorder(nil, container.NewCenter(buttonContainer), nil, nil, img)
	a.window.SetContent(content)
}

// startRecording begins the screen recording process
func (a *App) startRecording(img *canvas.Image, recordBtn *widget.Button, exportBtn *widget.Button) {
	// Create new recorder
	a.recorder = screen.NewRecorder(50) // 20 FPS

	// Start recorder
	a.recorder.Start()
	a.isRecording = true
	recordBtn.SetText("Stop Recording")
	exportBtn.Disable() // Disable export while recording

	// Process images from recorder
	go func() {
		for a.isRecording {
			select {
			case capturedImg := <-a.recorder.ImageChan:
				img.Image = capturedImg
				canvas.Refresh(img)
			case <-time.After(500 * time.Millisecond):
				// Timeout check, in case recording has stopped
				if !a.isRecording {
					return
				}
			}
		}
	}()
}

// promptForSaveDirectory shows a dialog to select save directory
func (a *App) promptForSaveDirectory(onSelected func()) {
	// Create save dialog - don't use SetFilter which causes the error
	folderDialog := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}

		if uri == nil {
			// User cancelled
			return
		}

		// Create recorder if needed
		if a.recorder == nil {
			a.recorder = screen.NewRecorder(50)
		}

		// Set save directory
		a.recorder.SetSaveDirectory(uri.Path())

		// Call the callback
		onSelected()
	}, a.window)

	// Don't set filter on folder dialog - that was causing the error
	folderDialog.Show()
}

// showEditor displays the editor window
func (a *App) showEditor() {
	if a.recorder == nil || a.isRecording {
		// Can't edit if no recording or currently recording
		return
	}

	// Create editor if not exists
	if a.editor == nil {
		a.editor = NewEditor(a, a.recorder)
	}

	// Show the editor
	a.editor.Show()
}
