# Build and run the client on Linux, or headless under Xvfb. --argstr toxcore
# URL (or a local path) and --argstr ref BRANCH pick another c-toxcore, and
# --arg trace true makes it log everything. `--arg c-toxcore PATH` takes a
# checkout as it is. The c-toxcore needs other/android, which builds toxcore
# for desktops too.
{ toxcore ? "https://github.com/iphydf/c-toxcore", ref ? "api-0.3", trace ? false
, c-toxcore ? builtins.fetchGit {
    url = toxcore;
    ref = "refs/heads/${ref}";
    submodules = true;
  }
}:
let
  inherit (import ((c-toxcore.outPath or c-toxcore) + "/other/android") { }) pkgs toxcore-desktop;
  toxcore-lib = toxcore-desktop.overrideAttrs (old: {
    cmakeFlags = old.cmakeFlags ++ pkgs.lib.optional trace "-DMIN_LOGGER_LEVEL=TRACE";
  });
  # nixpkgs doesn't have this version yet.
  sqlcipher = pkgs.sqlcipher.overrideAttrs (old: rec {
    version = "4.22.0";
    src = pkgs.fetchFromGitHub {
      owner = "sqlcipher";
      repo = "sqlcipher";
      rev = "v${version}";
      hash = "sha256-R1Rl5XnCpxSD1uS1NrqFp6VMaOAGZrokMLR5QbrZlqU=";
    };
    env = old.env // {
      NIX_CFLAGS_COMPILE = old.env.NIX_CFLAGS_COMPILE + " -DSQLITE_EXTRA_INIT_MUTEXED=sqlcipher_extra_init";
    };
  });
in
pkgs.mkShell {
  packages = with pkgs; [
    go
    pkg-config
    toxcore-lib
    sqlcipher
    # PulseAudio for calls.
    libpulseaudio
    pulseaudio
    # Gio on Linux.
    libGL
    libxkbcommon
    wayland
    vulkan-headers
    libx11
    libxcursor
    libxfixes
    libxcb
    # Running headless.
    xvfb
    mesa
    xdotool
    imagemagick
    # fonts/emoji.sh.
    (python3.withPackages (p: [ p.fonttools ]))
  ];
  # Mesa software rendering under Xvfb.
  __EGL_VENDOR_LIBRARY_DIRS = "${pkgs.mesa}/share/glvnd/egl_vendor.d";
  LIBGL_ALWAYS_SOFTWARE = "1";
  GOWORK = "off";
  # go-sqlite3 uses SQLCipher instead of its own SQLite.
  shellHook = ''
    export CGO_CFLAGS="-O2 -g -DUSE_LIBSQLITE3 $(pkg-config --cflags sqlcipher)"
    export CGO_LDFLAGS="$(pkg-config --libs sqlcipher)"
  '';
}
