"use strict";
const theme = document.querySelector("#theme");
function setDark(dark) {
  document.documentElement.classList.toggle("dark",dark);
  theme.textContent = dark ? "Light" : "Dark";
}
let dark = matchMedia("(prefers-color-scheme:dark)").matches;
try { dark = (localStorage.groveTheme || (dark ? "dark" : "light")) === "dark"; } catch {}
setDark(dark);
theme.hidden = false;
theme.onclick = () => {
  setDark(!document.documentElement.classList.contains("dark"));
  try { localStorage.groveTheme = document.documentElement.className || "light"; } catch {}
};
const find = document.querySelector("#find"), nav = document.querySelector("nav"), aside = document.querySelector("aside");
function search() {
  const query = find.value.trim().toLowerCase();
  aside.classList.toggle("filtered", !!query);
  nav.replaceChildren();
  for (const note of groveNotes) {
    if (query && !note.text.includes(query)) continue;
    const link = document.createElement("a");
    link.href = note.path;
    link.textContent = note.title;
    if (location.pathname.endsWith("/"+note.path) || location.pathname.endsWith("/"+note.path.slice(0,-5))) link.setAttribute("aria-current","page");
    nav.append(link);
  }
  if (!nav.childElementCount) nav.textContent = "No matching notes";
}
if (groveNotes.length) {
  aside.hidden = false;
  find.oninput = search;
  find.onkeydown = e => {
    if (e.key === "Enter") nav.querySelector("a")?.click();
    if (e.key === "Escape") { find.value = ""; search(); find.blur(); }
  };
  search();
}
