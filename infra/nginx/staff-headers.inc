# Security headers for the staff site. Included in every location that sets
# its own headers, because nginx drops inherited add_header directives there.
# Note: Next.js static export + InitColorSchemeScript + Emotion inject inline
# scripts/styles; tighten to hashes/nonces when build-time CSP generation ships.
add_header X-Content-Type-Options nosniff always;
add_header Referrer-Policy no-referrer always;
add_header X-Frame-Options DENY always;
add_header Permissions-Policy "camera=(self), microphone=(), geolocation=()" always;
add_header Content-Security-Policy "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; media-src 'self' blob:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'" always;
