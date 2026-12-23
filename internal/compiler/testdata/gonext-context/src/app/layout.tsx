import type { ReactNode } from "react";
import { Poppins } from "next/font/google";
import { ToastProvider } from "./ui/toast";

const poppins = Poppins({ weight: ["400", "600"], subsets: ["latin"], variable: "--font-poppins" });

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="es">
      <body className={poppins.variable}>
        <ToastProvider label="listo">
          <main>{children}</main>
        </ToastProvider>
      </body>
    </html>
  );
}
