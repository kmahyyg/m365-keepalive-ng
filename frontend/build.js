// build.js — copies static assets to dist after tailwind compiles CSS
const fs = require("fs");
const path = require("path");

function copyDir(src, dest) {
  fs.mkdirSync(dest, { recursive: true });
  for (const entry of fs.readdirSync(src, { withFileTypes: true })) {
    const s = path.join(src, entry.name);
    const d = path.join(dest, entry.name);
    if (entry.isDirectory()) {
      copyDir(s, d);
    } else {
      fs.copyFileSync(s, d);
    }
  }
}

fs.mkdirSync("dist/js", { recursive: true });
fs.mkdirSync("dist/css", { recursive: true });

fs.copyFileSync("src/index.html", "dist/index.html");
copyDir("src/js", "dist/js");

console.log("Frontend assets copied to dist/");
