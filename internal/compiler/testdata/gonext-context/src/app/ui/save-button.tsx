"use client";

import { saveNote } from "../actions";

export function SaveButton() {
  return <button type="button" onClick={() => saveNote()}>Guardar</button>;
}
