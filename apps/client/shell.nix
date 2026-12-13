# Build and run the client on Linux, or headless under Xvfb. --argstr toxcore
# URL (or a local path) and --argstr ref BRANCH pick another c-toxcore, and
# --arg trace true makes it log everything.
{ toxcore ? "https://github.com/TokTok/c-toxcore", ref ? "master", trace ? false }:
let
  pkgs = import (builtins.fetchTarball {
    url = "https://releases.nixos.org/nixpkgs/nixpkgs-26.11pre1126808.619c39f6eac5/nixexprs.tar.xz";
    sha256 = "sha256-3Xq+XlDu5l+UJ0cc+Jigs84+tz7Qu92NgXVHgJwC52M=";
  }) { };
  c-toxcore = pkgs.callPackage ./c-toxcore.nix { inherit ref trace; url = toxcore; };
in
pkgs.mkShell {
  packages = with pkgs; [
    go
    pkg-config
    c-toxcore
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
