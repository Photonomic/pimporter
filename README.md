# Photo Importer CLI

A command-line tool written in Go that monitors a specified directory for JPEG file changes and automatically imports them into a specified album in the macOS Photos application.

## Features

- Monitors a directory for new or modified JPEG files.
- Imports detected files into a specified album in Photos.
- Can create a macOS launch agent for automatic execution.

## Requirements

- Go (version 1.16 or later)
- macOS
- Necessary permissions to control the Photos app

## Installation

### Building the Application

1. Clone the repository:

   ```bash
   git clone https://github.com/yourusername/photoimporter.git
   cd photoimporter
   ```

2. Build the application:

   ```bash
   make build
   ```

### Installing the Application

After building, you can install the application to the appropriate directory:

```bash
make install
```

### Creating the Launchctl Service

Before creating the launchctl service, update the `Makefile` with your desired `WATCH_DIR` (the directory to monitor) and `ALBUM_NAME` (the album in Photos).

Then, create the launchctl service:

```bash
make create-service
```

## Usage

To run the application directly, you can use the following command:

```bash
./pimporter --watch /path/to/your/directory --album "Your Album Name"
```

### Running as a Service

Once you've created the launchctl service, it will automatically start on login and monitor the specified directory for changes.

To load the service:

```bash
launchctl load ~/Library/LaunchAgents/com.yourusername.photoimporter.plist
```

To unload the service:

```bash
launchctl unload ~/Library/LaunchAgents/com.yourusername.photoimporter.plist
```

## Film borders

pimporter can composite a film-negative-style border around each image before importing it into Photos. Film borders require ImageMagick at runtime — install it with `brew install imagemagick`.

### Flags

- `--border N` / `-b N` — adds an N-px white paper border around the finished image (defaults to 50 px when the flag is given without a value).
- `--film-style NAME` — selects the inner film-edge style painted between the image and the white paper border. Accepted values:
  - `none` — white paper border only; no film edge.
  - `line` — clean thin black frame, like a printed contact strip.
  - `carrier` — filed negative-carrier rough edge: a slightly irregular black rebate (default).
  - `brush` — heavy painterly border with a wide, expressive ragged edge.
  - `rebate` — subtle notched rebate edge, close to the original frame line.

Both flags are accepted by the main `pimporter` watcher command and by the `render` subcommand.

### render subcommand

Use `render` to preview a style on a single file without importing to Photos:

```bash
pimporter render in.jpg out.jpg --border 60 --film-style carrier
```

This is useful for visually comparing styles before committing to a setting for the watcher.

## Contributing

Feel free to open issues or submit pull requests if you want to contribute!

## License

This project is licensed under the MIT License - see the [LICENSE](LICENSE) file for details.
