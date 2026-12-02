# Security headers for the buyer site. Included in every location that sets
# its own headers, because nginx drops inherited add_header directives there.
# Note: Next.js static export emits inline RSC hydration scripts; replace
# 'unsafe-inline' with build-time script hashes when strict-dynamic CSP ships.
add_header X-Content-Type-Options nosniff always;
add_header Referrer-Policy strict-origin-when-cross-origin always;
add_header X-Frame-Options DENY always;
add_header Permissions-Policy "camera=(), microphone=(), geolocation=()" always;
add_header Content-Security-Policy "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'" always;
