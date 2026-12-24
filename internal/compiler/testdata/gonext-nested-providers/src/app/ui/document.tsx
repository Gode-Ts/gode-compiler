import type { ReactElement, ReactNode } from "react";
import { ThemeProvider, ToastProvider } from "./providers";

export async function renderDocument(content: ReactNode): Promise<ReactElement> {
  const theme = await Promise.resolve("dark");
  return (
    <html lang="es">
      <body>
        <ThemeProvider theme={theme}>
          <ToastProvider>{content}</ToastProvider>
        </ThemeProvider>
      </body>
    </html>
  );
}
