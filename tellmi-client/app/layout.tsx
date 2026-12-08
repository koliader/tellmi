import type { Metadata } from "next";
import "./globals.css";
import { Google_Sans } from "next/font/google";
import { cn } from "@/lib/utils";
import { Providers } from "@/src/widgets/Providers/ui";
import { Toaster } from "@/components/ui/toast";
import { THEME_INIT_SCRIPT } from "@/src/share/lib/theme";

const googleSans = Google_Sans({
  subsets: ["latin"],
  variable: "--font-sans",
  display: "swap",
});

export const metadata: Metadata = {
  title: {
    default: "Tellmi",
    template: "%s · Tellmi",
  },
  description: "A place to post, then talk about it.",

  applicationName: "Tellmi",
  openGraph: {
    title: "Tellmi",
    description: "A place to post, then talk about it.",
    type: "website",
    siteName: "Tellmi",
  },
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html
      lang="en"
      className={cn("h-full", "antialiased", "font-sans", googleSans.variable)}
      suppressHydrationWarning
    >
      <head>
        <script dangerouslySetInnerHTML={{ __html: THEME_INIT_SCRIPT }} />
      </head>
      <body className="min-h-full flex flex-col">
        <Providers>
          <Toaster />
          <div className="flex flex-1 flex-col pb-16 sm:pb-0">{children}</div>
        </Providers>
      </body>
    </html>
  );
}
