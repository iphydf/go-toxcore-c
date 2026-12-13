# c-toxcore with the experimental headers the binding uses.
{ lib, stdenv, cmake, pkg-config, libsodium, libopus, libvpx
, url ? "https://github.com/TokTok/c-toxcore", ref ? "master", trace ? false }:
stdenv.mkDerivation {
  pname = "c-toxcore";
  version = ref;
  src = builtins.fetchGit {
    inherit url;
    ref = "refs/heads/${ref}";
    submodules = true;
  };
  nativeBuildInputs = [ cmake pkg-config ];
  buildInputs = [ libsodium libopus libvpx ];
  cmakeFlags = [
    "-DUNITTEST=OFF"
    "-DDHT_BOOTSTRAP=OFF"
    "-DBOOTSTRAP_DAEMON=OFF"
    "-DMUST_BUILD_TOXAV=ON"
    "-DEXPERIMENTAL_API=ON"
    "-DCMAKE_POSITION_INDEPENDENT_CODE=ON"
    "-DCMAKE_INSTALL_LIBDIR=lib"
    "-DCMAKE_INSTALL_INCLUDEDIR=include"
  ] ++ lib.optional trace "-DMIN_LOGGER_LEVEL=TRACE";
}
