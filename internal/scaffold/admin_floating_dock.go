package scaffold

// The floating dock: the two things that are available from every page
// regardless of what is on it.
//
// Both of these have a history. The quick-access button was removed in
// v3.532.0 because it floated over the last row of the page: at 1440 it sat on
// the "Last" pagination button, at 375 on the search field. The Ask button
// arrived in v3.608.0 in the top bar, where a feature people are told to try
// is one of five small grey icons.
//
// Removing it was the wrong fix for the right problem. What was broken was not
// a button in the corner, which is where every product in this category puts
// its assistant; it was that nothing reserved the corner, so the content ran
// underneath. The dock reserves it: the layout pads the bottom of <main> by
// more than the dock is tall, and a test holds the two numbers together.
//
// Side by side rather than stacked, which is the same reservation for two
// buttons as for one. A column of three would be a menu, and a menu of two
// items is a menu nobody opens.

// adminFloatingDock emits components/chrome/FloatingDock.tsx.
func adminFloatingDock() string {
	return `"use client";

import { useEffect, useState } from "react";

import { AskLauncher } from "@/components/ai/AskLauncher";
import { QuickAccess } from "./QuickAccess";

type Corner = "bottom-left" | "bottom-center" | "bottom-right";

// The same key quick access has always stored its own configuration under, so
// somebody who moved the button to the left years ago still finds it there.
// The corner belongs to the dock now, because two buttons in different corners
// would be two things to reserve room for.
const STORAGE_KEY = "grit-quick-access";

const CORNERS: Record<Corner, string> = {
  "bottom-left": "bottom-6 left-6 md:left-20",
  "bottom-center": "bottom-6 left-1/2 -translate-x-1/2",
  "bottom-right": "bottom-6 right-6",
};

function storedCorner(): Corner {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    const position = raw ? (JSON.parse(raw) as { position?: Corner }).position : undefined;
    return position && position in CORNERS ? position : "bottom-right";
  } catch {
    return "bottom-right";
  }
}

export function FloatingDock() {
  const [corner, setCorner] = useState<Corner>("bottom-right");

  useEffect(() => {
    const read = () => setCorner(storedCorner());
    read();
    // storage fires in OTHER tabs only, so the config editor in this one
    // announces itself. Without the custom event, moving the dock appears to
    // do nothing until a reload.
    window.addEventListener("storage", read);
    window.addEventListener("grit:quick-access", read);
    return () => {
      window.removeEventListener("storage", read);
      window.removeEventListener("grit:quick-access", read);
    };
  }, []);

  return (
    // print:hidden, because a button that does nothing on paper is ink.
    <div className={"fixed z-40 flex items-center gap-3 print:hidden " + CORNERS[corner]}>
      <QuickAccess />
      <AskLauncher />
    </div>
  );
}
`
}

// dockButtonClasses is the shape both dock buttons share.
//
// Not the Button primitive: these are 48px circles over the page with a
// shadow, which is a different thing from a button in a form, and giving the
// primitive a "floating" variant would put a shadow in the swap contract for
// the sake of two call sites.
const dockButtonClasses = "inline-flex h-12 w-12 items-center justify-center rounded-xl shadow-lg " +
	"transition-[color,background-color,transform] duration-[var(--t-press)] " +
	"motion-safe:hover:scale-105 motion-safe:active:scale-[0.97] " +
	"focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"
