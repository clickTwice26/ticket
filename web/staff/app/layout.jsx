import '@fontsource-variable/onest';
import InitColorSchemeScript from '@mui/material/InitColorSchemeScript';
import './globals.css';
import { Providers } from '../components/Providers';

export const metadata = {
  title: 'Kachim Comms · Staff',
  description: 'Organizer dashboard and gate scanner.',
  robots: { index: false, follow: false },
};

export const viewport = {
  width: 'device-width',
  initialScale: 1,
  viewportFit: 'cover',
};

export default function RootLayout({ children }) {
  return (
    <html lang="en" suppressHydrationWarning>
      <body>
        <InitColorSchemeScript attribute="class" defaultMode="system" />
        <Providers>{children}</Providers>
      </body>
    </html>
  );
}
