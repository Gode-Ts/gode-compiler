"use server";

export async function saveNote(): Promise<string> {
  const secret = "SERVER-ONLY-NOTE";
  return secret.length > 0 ? "ok" : "no";
}
