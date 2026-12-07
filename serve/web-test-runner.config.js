import { playwrightLauncher } from '@web/test-runner-playwright';
import { visualRegressionPlugin } from '@web/test-runner-visual-regression/plugin';

const updateGoldens = process.argv.includes('--update-goldens');

const cemPort = process.env.CEM_TEST_PORT || '9876';

export default {
  files: [
    'middleware/routes/templates/**/*.test.js',
    'testdata/frontend-tests/**/*.test.js'
  ],
  nodeResolve: true,
  // Only show errors in browser logs, filter out dev mode warnings
  filterBrowserLogs: ({ type }) => type === 'error',
  browsers: [
    playwrightLauncher({ product: 'chromium' }),
    playwrightLauncher({ product: 'firefox' }),
    // WebKit disabled due to missing system dependencies
    // playwrightLauncher({ product: 'webkit' }),
  ],
  testFramework: {
    config: {
      timeout: 5000,
    },
  },
  coverage: true,
  coverageConfig: {
    reportDir: 'coverage/frontend',
    exclude: [
      '**/__cem/**',  // Exclude virtual modules served by mock server
      '**/node_modules/**',
      '**/elements/cem-pf-v6-*/**',  // Generated Lit element bundles (decorator boilerplate)
      '**/elements/cem-*/**',    // Generated Lit element bundles (decorator boilerplate)
    ],
    threshold: {
      statements: 75,
      branches: 70,
      functions: 75,
      lines: 75,
    },
  },
  plugins: [
    visualRegressionPlugin({
      update: updateGoldens,
      // Only run visual tests in Chromium to avoid x-browser flakiness
      browsers: ['chromium'],
      diffOptions: {
        threshold: 0.05,  // 5% tolerance for rendering differences
      },
      baseDir: 'middleware/routes/testdata/frontend/visual-goldens',
    }),
  ],
  browserStartTimeout: 30000,
  testsStartTimeout: 20000,
  testsFinishTimeout: 60000,
  // Proxy /__cem/ routes to real cem serve instance
  middleware: [
    async (ctx, next) => {
      // rendering=chromeless iframes would otherwise request the WTR test
      // page itself (session URL is `/`), booting a second test client in
      // the iframe that trips "page was reloaded" detection. Chromeless
      // pages have no chrome, so serve a blank page instead. Scoped to test
      // pages only: /__cem/ chromeless routes belong to the cem serve proxy.
      if (ctx.URL.searchParams.get('rendering') === 'chromeless' && !ctx.url.startsWith('/__cem/')) {
        ctx.status = 200;
        ctx.type = 'html';
        ctx.body =
          '<!DOCTYPE html><html><head><title>chromeless</title></head><body></body></html>';
        return;
      }
      await next();
    },
    async (ctx, next) => {
      if (ctx.url.startsWith('/__cem/')) {
        // Proxy to real cem serve instance
        const proxyUrl = `http://localhost:${cemPort}${ctx.url}`;
        try {
          const response = await fetch(proxyUrl);
          ctx.status = response.status;
          ctx.type = response.headers.get('content-type');
          ctx.body = await response.text();
        } catch (error) {
          console.error(`Failed to proxy ${ctx.url}:`, error.message);
          ctx.status = 502;
          ctx.body = `Proxy error: ${error.message}`;
        }
        return;
      }
      await next();
    },
  ],
};
