const fs = require('fs');
const path = require('path');

// The layer ZIP's lockfile only covers externals. Record the bundled packages
// separately so cdxgen can resolve both trees, even when versions differ.
function writeBundleLockfile(stats) {
  if (stats.hasErrors()) return;

  const root = path.resolve(__dirname, '../..');
  const { packages, lockfileVersion } = require('../../package-lock.json');
  const bundled = { '': packages[path.relative(root, __dirname)] };

  function addModule({ nameForCondition, modules = [] }) {
    modules.forEach(addModule);
    if (!nameForCondition) return;

    let dir = path.relative(root, path.dirname(nameForCondition));
    while (dir.includes('node_modules/')) {
      if (packages[dir]) {
        bundled[dir] = packages[dir];
        return;
      }
      dir = path.dirname(dir);
    }
  }

  for (const chunk of stats.toJson().chunks) chunk.modules.forEach(addModule);
  fs.writeFileSync(
    'build/bundle-lock.json',
    JSON.stringify({ lockfileVersion, packages: bundled }),
  );
}

module.exports = {
  plugins: [
    compiler => compiler.hooks.done.tap('BundleLockfile', writeBundleLockfile),
  ],
  entry: './src/wrapper.ts',
  target: 'node',
  mode: 'production',
  externalsPresets: { node: true }, // in order to ignore built-in modules like path, fs, etc.
  externals: ['import-in-the-middle', '@aws-sdk', 'require-in-the-middle'],
  output: {
    path: path.resolve('./build/src'),
    filename: 'wrapper.js',
    library: {
      type: 'commonjs2',
    },
  },
  resolve: {
    extensions: ['.ts', '.js', '.mjs'],
    modules: [path.resolve('./src'), 'node_modules'],
  },
  module: {
    rules: [
      {
        test: /\.ts$/,
        use: [
          {
            loader: 'ts-loader',
            options: {
              configFile: 'tsconfig.webpack.json',
            },
          },
        ],
        exclude: /node_modules/,
      },
    ],
  },
  optimization: {
    minimize: true,
    providedExports: true,
    usedExports: true,
  },
};
