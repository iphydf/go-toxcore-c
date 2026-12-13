# The tools android/build.sh needs, on NixOS. `--arg c-toxcore PATH` takes a local checkout.
{
  c-toxcore ? builtins.fetchGit {
    url = "https://github.com/TokTok/c-toxcore";
    rev = "844cd6156236b66ee65f0a3ecea46502b1d31474";
    submodules = true;
  },
}:
let
  android = import ((c-toxcore.outPath or c-toxcore) + "/other/android") { };
  inherit (android) pkgs;
in
android.shell {
  platformVersions = [ "35" ];
  buildToolsVersions = [ "35.0.0" ];
  packages = with pkgs; [
    go pkg-config-unwrapped zip unzip curl
    # fonts/emoji.sh.
    (python3.withPackages (p: [ p.fonttools ]))
  ];
  env.GOWORK = "off";
}
