package ui

import (
	"image/color"
	"path/filepath"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/prosamik/productDemo/pkg/screen"
)

// DarkTheme provides a custom dark theme for the application
type DarkTheme struct {
}

var _ fyne.Theme = (*DarkTheme)(nil)

// Color returns the color for the specified ThemeColorName
func (t *DarkTheme) Color(name fyne.ThemeColorName, variant fyne.ThemeVariant) color.Color {
	switch name {
	case theme.ColorNameBackground:
		return color.NRGBA{20, 20, 22, 255} // Dark gray background
	case theme.ColorNameButton:
		return color.NRGBA{90, 98, 244, 255} // Purple accent
	case theme.ColorNameDisabled:
		return color.NRGBA{60, 60, 62, 128}
	case theme.ColorNameForeground:
		return color.NRGBA{240, 240, 240, 255}
	case theme.ColorNameHover:
		return color.NRGBA{100, 108, 255, 255}
	case theme.ColorNamePlaceHolder:
		return color.NRGBA{160, 160, 160, 255}
	case theme.ColorNamePrimary:
		return color.NRGBA{90, 98, 244, 255} // Purple accent
	case theme.ColorNameScrollBar:
		return color.NRGBA{60, 60, 62, 255}
	case theme.ColorNameShadow:
		return color.NRGBA{0, 0, 0, 128}
	default:
		return theme.DefaultTheme().Color(name, variant)
	}
}

// Font returns the font resource for the specified TextStyle and TextSize
func (t *DarkTheme) Font(style fyne.TextStyle) fyne.Resource {
	return theme.DefaultTheme().Font(style)
}

// Icon returns the icon resource for the specified IconName
func (t *DarkTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return theme.DefaultTheme().Icon(name)
}

// Size returns the size for the specified ThemeSizeName
func (t *DarkTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNamePadding:
		return 4
	case theme.SizeNameInlineIcon:
		return 20
	case theme.SizeNameScrollBar:
		return 8
	case theme.SizeNameScrollBarSmall:
		return 4
	case theme.SizeNameText:
		return 14
	case theme.SizeNameCaptionText:
		return 12
	case theme.SizeNameSeparatorThickness:
		return 1
	default:
		return theme.DefaultTheme().Size(name)
	}
}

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
	// Last saved directory
	lastSavedDir string
	// Preview canvas
	previewCanvas *canvas.Image
}

// NewApp creates a new UI application
func NewApp() *App {
	a := app.NewWithID("com.prosamik.screendemo")

	// Set custom theme
	a.Settings().SetTheme(&DarkTheme{})

	// Try to load last saved directory from preferences
	lastDir := a.Preferences().String("last_save_dir")

	return &App{
		fyneApp:      a,
		isRecording:  false,
		lastSavedDir: lastDir,
	}
}

// Run starts the UI application
func (a *App) Run() {
	a.window = a.fyneApp.NewWindow("ScreenDemo")
	a.window.Resize(fyne.NewSize(960, 700))
	a.window.CenterOnScreen()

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
	// Create preview canvas
	a.previewCanvas = canvas.NewImageFromImage(nil)
	a.previewCanvas.FillMode = canvas.ImageFillStretch

	// Create control buttons with modern styling
	recordBtn := widget.NewButtonWithIcon("", theme.MediaRecordIcon(), nil)
	recordBtn.Importance = widget.HighImportance

	exportBtn := widget.NewButtonWithIcon("", theme.DocumentSaveIcon(), nil)
	exportBtn.Disable() // Disable until recording is stopped

	// Set record button action
	recordBtn.OnTapped = func() {
		if a.isRecording {
			// Disable the button while stopping to prevent multiple clicks
			recordBtn.Disable()
			exportBtn.Disable()

			// Show a progress dialog while stopping
			progress := dialog.NewProgress("Stopping Recording", "Saving frames...", a.window)
			progress.Show()

			// Stop recorder in a goroutine to prevent UI blocking
			go func() {
				// Stop the recorder
				a.recorder.Stop()

				// Wait briefly to ensure stopping is complete
				time.Sleep(500 * time.Millisecond)

				// Update UI state (back on main thread)
				a.isRecording = false
				recordBtn.Enable()
				recordBtn.SetIcon(theme.MediaRecordIcon())
				exportBtn.Enable()

				// Hide progress dialog
				progress.Hide()

				// If we have frames, show the editor
				if a.recorder != nil && len(a.recorder.Frames) > 0 {
					// Show editor window instead of export dialog
					a.showEditor()
				} else {
					dialog.ShowInformation("Recording Failed",
						"No frames were captured during recording. Please try again.",
						a.window)
				}
			}()
		} else {
			// First time? Ask for save directory
			if a.recorder == nil || a.recorder.SaveDir == "" {
				a.promptForSaveDirectory(func() {
					a.startRecording(a.previewCanvas, recordBtn, exportBtn)
				})
			} else {
				a.startRecording(a.previewCanvas, recordBtn, exportBtn)
			}
		}
	}

	// Set export button action
	exportBtn.OnTapped = func() {
		a.showExportDialog()
	}

	// Create timeline slider for when reviewing
	timelineSlider := widget.NewSlider(0, 1)
	timelineSlider.Step = 0.01
	timelineSlider.Disable() // Disabled initially

	// Create title bar
	titleLabel := widget.NewLabelWithStyle("ScreenDemo", fyne.TextAlignCenter, fyne.TextStyle{Bold: true})

	// Create button container with spacing
	buttonContainer := container.NewHBox(
		layout.NewSpacer(),
		recordBtn,
		widget.NewSeparator(),
		exportBtn,
		layout.NewSpacer(),
	)

	// Create timeline container
	timelineContainer := container.NewBorder(
		nil,
		nil,
		widget.NewLabel("0:00"),
		widget.NewLabel("0:00"),
		timelineSlider,
	)

	// Main layout
	mainContent := container.NewBorder(
		container.NewVBox(
			titleLabel,
			widget.NewSeparator(),
		),
		container.NewVBox(
			widget.NewSeparator(),
			timelineContainer,
			buttonContainer,
		),
		nil,
		nil,
		a.previewCanvas,
	)

	// Set window content
	a.window.SetContent(mainContent)
}

// startRecording begins the screen recording process
func (a *App) startRecording(img *canvas.Image, recordBtn *widget.Button, exportBtn *widget.Button) {
	// Create new recorder with higher frame rate for smoother recording
	a.recorder = screen.NewRecorder(25) // ~40 FPS (25ms between frames)

	// Set last used directory if available
	if a.lastSavedDir != "" {
		a.recorder.SetSaveDirectory(a.lastSavedDir)
	}

	// Start recorder
	a.recorder.Start()
	a.isRecording = true
	recordBtn.SetIcon(theme.MediaStopIcon())
	exportBtn.Disable() // Disable export while recording

	// Process images from recorder with more frequent updates
	go func() {
		for a.isRecording {
			select {
			case capturedImg := <-a.recorder.ImageChan:
				// Update UI on main thread to prevent flickering
				img.Image = capturedImg
				canvas.Refresh(img)
			case <-time.After(100 * time.Millisecond): // More frequent checks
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
	// Use last directory if available
	var startDir fyne.ListableURI
	var err error

	if a.lastSavedDir != "" {
		startDir, err = storage.ListerForURI(storage.NewFileURI(a.lastSavedDir))
		if err != nil {
			startDir = nil
		}
	}

	// Create save dialog
	folderDialog := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}

		if uri == nil {
			// User cancelled
			return
		}

		// Save the directory for future use
		a.lastSavedDir = uri.Path()
		a.fyneApp.Preferences().SetString("last_save_dir", a.lastSavedDir)

		// Create recorder if needed
		if a.recorder == nil {
			a.recorder = screen.NewRecorder(33)
		}

		// Set save directory
		a.recorder.SetSaveDirectory(uri.Path())

		// Call the callback
		onSelected()
	}, a.window)

	if startDir != nil {
		folderDialog.SetLocation(startDir)
	}

	folderDialog.Resize(fyne.NewSize(700, 500))
	folderDialog.Show()
}

// showExportDialog displays a dialog to export the recording as video
func (a *App) showExportDialog() {
	if a.recorder == nil || len(a.recorder.ZoomPoints) == 0 {
		dialog.ShowInformation("No Recording", "There is no recording to export.", a.window)
		return
	}

	// Get last export settings
	settings := a.recorder.GetLastExportSettings()

	// Create form elements
	formatSelect := widget.NewSelect([]string{"mp4", "mov", "avi"}, nil)
	formatSelect.SetSelected(settings.Format)

	codecSelect := widget.NewSelect([]string{"h264", "vp9", "hevc"}, nil)
	codecSelect.SetSelected(settings.Codec)

	// Resolution radio buttons
	resolutions := []string{"720p", "1080p", "2K", "4K"}
	resolutionGroup := widget.NewRadioGroup(resolutions, nil)

	// Set default resolution based on settings
	if settings.Height == 720 {
		resolutionGroup.SetSelected("720p")
	} else if settings.Height == 1080 {
		resolutionGroup.SetSelected("1080p")
	} else if settings.Height == 1440 {
		resolutionGroup.SetSelected("2K")
	} else if settings.Height == 2160 {
		resolutionGroup.SetSelected("4K")
	} else {
		resolutionGroup.SetSelected("1080p")
	}

	// Create export dialog content
	formItems := []*widget.FormItem{
		widget.NewFormItem("Export as", formatSelect),
		widget.NewFormItem("Codec", codecSelect),
		widget.NewFormItem("Output Size", resolutionGroup),
	}
	form := widget.NewForm(formItems...)

	// Show custom dialog
	exportDialog := dialog.NewCustom("Export Recording", "Cancel", form, a.window)
	exportDialog.SetButtons([]fyne.CanvasObject{
		widget.NewButton("Cancel", func() {
			exportDialog.Hide()
		}),
		widget.NewButton("Export to file", func() {
			// Hide dialog
			exportDialog.Hide()

			// Show file save dialog
			a.showSaveFileDialog(formatSelect.Selected, codecSelect.Selected, resolutionGroup.Selected)
		}),
	})

	exportDialog.Resize(fyne.NewSize(400, 300))
	exportDialog.Show()
}

// showSaveFileDialog shows a dialog to save the video file
func (a *App) showSaveFileDialog(format, codec, resolution string) {
	// Create file save dialog
	saveDialog := dialog.NewFileSave(func(writer fyne.URIWriteCloser, err error) {
		if err != nil {
			dialog.ShowError(err, a.window)
			return
		}

		if writer == nil {
			// User cancelled
			return
		}

		// Close writer (we'll use the path directly with ffmpeg)
		writer.Close()

		// Get output path
		outputPath := writer.URI().Path()

		// Ensure it has the correct extension
		if filepath.Ext(outputPath) != "."+format {
			outputPath += "." + format
		}

		// Create export settings
		settings := screen.VideoExportSettings{
			Format: format,
			Codec:  codec,
			Fps:    30,
		}

		// Set resolution based on selection
		switch resolution {
		case "720p":
			settings.Width = 1280
			settings.Height = 720
		case "1080p":
			settings.Width = 1920
			settings.Height = 1080
		case "2K":
			settings.Width = 2560
			settings.Height = 1440
		case "4K":
			settings.Width = 3840
			settings.Height = 2160
		default:
			settings.Width = 1920
			settings.Height = 1080
		}

		// Save settings for next time
		a.recorder.SetExportSettings(settings)

		// Show progress dialog
		progress := dialog.NewProgress("Exporting Video", "Processing frames...", a.window)
		progress.Show()

		// Export video in a goroutine
		go func() {
			err := a.recorder.ExportVideo(outputPath, settings)

			// Hide progress
			progress.Hide()

			// Show result
			if err != nil {
				dialog.ShowError(err, a.window)
			} else {
				dialog.ShowInformation("Export Complete",
					"Video saved to:\n"+outputPath,
					a.window)
			}
		}()
	}, a.window)

	// Set initial directory
	if a.lastSavedDir != "" {
		startDir, err := storage.ListerForURI(storage.NewFileURI(a.lastSavedDir))
		if err == nil {
			saveDialog.SetLocation(startDir)
		}
	}

	// Set filter for the selected format
	saveDialog.SetFilter(storage.NewExtensionFileFilter([]string{"." + format}))
	saveDialog.SetFileName("recording." + format)

	saveDialog.Resize(fyne.NewSize(700, 500))
	saveDialog.Show()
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
