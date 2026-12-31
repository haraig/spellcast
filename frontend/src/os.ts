// What differs between the systems in the frontend.

/** Whether the app runs on macOS. */
export const isMac = navigator.platform.startsWith("Mac");

/** The name of a keyboard shortcut, for example "Ctrl+D" or "Cmd+D". */
export function shortcut(key: string, mac: boolean): string {
  return `${mac ? "Cmd" : "Ctrl"}+${key}`;
}
