import { defineConfig } from "mygo-cli";
import { appInfo } from "./src/app-info.ts";

export default defineConfig({
  name: "ETSDB Studio",
  identifier: "com.example.etsdbstudio",
  version: appInfo.version,
  windows: {
    icon: "design/app-icon/etsdb-studio-icon.ico",
    installerInclude: "packaging/windows-languages.nsh",
  },
  // `mygo dev` runs devCommand and loads devUrl; `mygo build` runs
  // buildCommand and embeds frontendDist into the app.
  devUrl: "http://localhost:5173",
  devCommand: "npm run dev:web",
  buildCommand: "npm run build:web",
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
  // Phones: `mygo dev -platform ios` and `-platform android` run the app on a
  // simulator, an emulator or a device (`mygo devices` lists them, and
  // `mygo doctor` tells what is missing). What devices and stores need:
  // ios: { team: "ABCDE12345", infoPlist: { NSCameraUsageDescription: "Scan receipts." } },
  // android: { keystore: "upload.jks", keyAlias: "upload", permissions: ["CAMERA"] },
});
