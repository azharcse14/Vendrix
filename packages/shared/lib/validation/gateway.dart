/// SSLCommerz er gateway origin (8.9; Go er `gatewayHosts` er sathe ek). CSP `form-action` o eta (10.15 item 4).
const gatewayOrigins = [
  'https://sandbox.sslcommerz.com',
  'https://securepay.sslcommerz.com',
];

/// Redirect kora jabe kina. Origin er porei `/` chai, tai userinfo, port, `\` ba lomba host diye onno jaygay jay na.
bool isGatewayUrl(String url) =>
    gatewayOrigins.any((o) => url.startsWith('$o/'));
