# Build and run the client on Linux, or headless under Xvfb. --argstr toxcore
# URL (or a local path) and --argstr ref BRANCH pick another c-toxcore, and
# --arg trace true makes it log everything. `--arg c-toxcore PATH` takes a
# checkout as it is. The c-toxcore needs other/android, which builds toxcore
# for desktops too.
{ toxcore ? "https://github.com/iphydf/c-toxcore", ref ? "array-params", trace ? false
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
in
pkgs.mkShell {
  packages = with pkgs; [
    go
    pkg-config
    toxcore-lib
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
}
