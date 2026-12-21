export async function GET() {
  await new Promise((resolve) => setTimeout(resolve, 300))
  return new Response("late")
}
