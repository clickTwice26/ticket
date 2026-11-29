import './globals.css';

export const metadata = {
  title: 'Kachim Comms',
  description: 'Concert tickets from Kachim Comms.',
};

export const viewport = {
  width: 'device-width',
  initialScale: 1,
  viewportFit: 'cover',
};

export default function RootLayout({ children }) {
  return (
    <html lang="en">
      <body>{children}</body>
    </html>
  );
}
