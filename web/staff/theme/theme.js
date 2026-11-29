import { createTheme } from '@mui/material/styles';

// Material, tuned to a Material 3 tone: a larger shape scale, tonal fills
// instead of grey hairlines, and pill controls. No colour is hard-coded here:
// every fill is theme.alpha() over a palette key, so it follows the palette
// in both colour schemes. See docs/DESIGN_GUIDELINES.md §2.

export const CHIP_COLORS = ['primary', 'secondary', 'success', 'warning', 'error', 'info'];

// cssVariables is on, so palette values are CSS variables in both schemes.
const palette = (theme) => theme.vars.palette;

/** A translucent fill over a palette colour (`key` is e.g. 'primary'). */
export const tonal = (theme, key, opacity) => theme.alpha(palette(theme)[key].main, opacity);

/** Text colour for a tonal fill: the dark shade on light, the light shade on dark. */
const onTonal = (theme, key) => ({
  color: palette(theme)[key].dark,
  ...theme.applyStyles('dark', { color: palette(theme)[key].light }),
});

// Kachim colours, taken from the turtle logo (web/buyer/brand/logo-turtle.png):
// field green #609966, shell #3f513b / #5d7555, cream #edf1d6, bubble #f9e258.
// Light uses the logo greens, darkened so text keeps 4.5:1 contrast.
const KACHIM = {
  light: {
    palette: {
      primary: { main: '#3d7344', light: '#609966', dark: '#2c5232', contrastText: '#ffffff' },
      secondary: { main: '#f9e258', light: '#fbec95', dark: '#6b5d00', contrastText: '#1c2519' },
      background: { default: '#f4f6e8', paper: '#fbfcf5' },
      text: { primary: '#1f2a1d', secondary: '#4f5d4a' },
      divider: 'rgba(63, 81, 59, 0.16)',
    },
  },
  // Dark follows the event poster (web/buyer/brand/theme-poster.png): charcoal
  // #1c1c1c with gold #f6c544, and the turtle green as the second colour.
  dark: {
    palette: {
      primary: { main: '#f6c544', light: '#f9e258', dark: '#c99a24', contrastText: '#161616' },
      secondary: { main: '#8fc495', light: '#b4dbb8', dark: '#609966', contrastText: '#161616' },
      background: { default: '#161616', paper: '#1f1f1f' },
      text: { primary: '#f3eedf', secondary: '#a8a294' },
      divider: 'rgba(243, 238, 223, 0.12)',
    },
  },
};

function makeTheme(colorSchemes) {
  return createTheme({
    // CSS variables switched by a class on <html>. InitColorSchemeScript in the
    // root layout sets that class before first paint from the saved choice
    // (light, dark or system), so a static export does not flash.
    cssVariables: { colorSchemeSelector: 'class' },
    colorSchemes,
    shape: { borderRadius: 12 },
    typography: {
      fontFamily: "'Onest Variable', system-ui, -apple-system, 'Segoe UI', 'Noto Sans Bengali', sans-serif",
      button: { textTransform: 'none', fontWeight: 600 },
    },
    components: {
      MuiButton: {
        defaultProps: { disableElevation: true },
        styleOverrides: { root: { borderRadius: 999 } },
      },
      MuiCard: { styleOverrides: { root: { borderRadius: 16 } } },
      MuiPaper: { styleOverrides: { outlined: { borderRadius: 16 } } },
      MuiDialog: {
        styleOverrides: {
          // Below sm a dialog takes back its 32px margin, so a phone dialog is
          // not a sliver.
          paper: ({ theme: t }) => ({
            borderRadius: 28,
            [t.breakpoints.down('sm')]: { margin: t.spacing(2), width: `calc(100% - ${t.spacing(4)})` },
          }),
        },
      },
      MuiChip: {
        styleOverrides: { root: { fontWeight: 600 } },
        variants: [
          {
            props: { variant: 'filled', color: 'default' },
            style: ({ theme: t }) => ({ backgroundColor: tonal(t, 'primary', 0.12), ...onTonal(t, 'primary') }),
          },
          ...CHIP_COLORS.map((key) => ({
            props: { variant: 'filled', color: key },
            style: ({ theme: t }) => ({ backgroundColor: tonal(t, key, 0.16), ...onTonal(t, key) }),
          })),
        ],
      },
      MuiTabs: { defaultProps: { variant: 'scrollable', allowScrollButtonsMobile: true } },
      MuiTableCell: {
        styleOverrides: {
          // A tinted header row instead of a heavy rule; it scrolls with the table.
          head: ({ theme: t }) => ({ backgroundColor: tonal(t, 'primary', 0.06), fontWeight: 600, whiteSpace: 'nowrap' }),
        },
      },
      MuiAppBar: { defaultProps: { elevation: 0, color: 'inherit' } },
      MuiListItemButton: {
        styleOverrides: {
          root: ({ theme: t }) => ({
            borderRadius: 999,
            '&.Mui-selected': { backgroundColor: tonal(t, 'primary', 0.12), ...onTonal(t, 'primary') },
          }),
        },
      },
    },
  });
}

/** The colour themes staff can pick from the profile menu; the first is the default. */
export const THEMES = {
  kachim: { label: 'Kachim', theme: makeTheme(KACHIM) },
  classic: { label: 'Classic', theme: makeTheme({ light: true, dark: true }) },
};
export const DEFAULT_THEME = 'kachim';
export const theme = THEMES[DEFAULT_THEME].theme;
