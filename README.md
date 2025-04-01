# ProductDemo - Screen Recorder

A Go application that records the screen and follows the mouse cursor, with everything rendered in Go.

## Features

- Screen recording with mouse cursor tracking
- Zoom effect on mouse click locations
- Simple UI built with Fyne
- Real-time rendering
- Start/stop recording functionality
- Recording editor to manage zoom effects
- Export recordings to disk

## Requirements

- Go 1.18 or higher
- Required C dependencies for Fyne and Robotgo

### macOS Dependencies

For macOS, you'll need:

```bash
# Install Xcode Command Line Tools
xcode-select --install

# Install required dependencies via Homebrew
brew install golang gcc libpng freetype

# For Robotgo
brew install pkg-config cmake
```

## Installation

1. Clone the repository:
   ```bash
   git clone https://github.com/prosamik/productDemo.git
   cd productDemo
   ```

2. Install Go dependencies:
   ```bash
   go mod tidy
   ```

## Usage

Run the application:

```bash
go run cmd/productDemo/main.go
```

Or build and run the binary:

```bash
go build -o productDemo cmd/productDemo/main.go
./productDemo
```

### Application Workflow

1. When you first start the application, it will ask you to select a directory to save recordings.
2. Click "Start Recording" to begin capturing your screen.
3. The application will track your mouse movements and highlight them with a red circle.
4. When you click your mouse, a zoom effect will be applied to that location.
5. Click "Stop Recording" to end the capture.
6. Click "Edit Recording" to open the editor.
7. In the editor, you can:
   - Navigate through frames using the slider or buttons
   - View all detected click points
   - Enable or disable zoom effects for each point
   - Export the final recording

## Project Structure

- `cmd/productDemo/` - Main application entry point
- `pkg/screen/` - Screen recording and mouse tracking functionality
- `pkg/ui/` - User interface components

## License

MIT 