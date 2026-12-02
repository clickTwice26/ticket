import { act, render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useTheme } from '@mui/material/styles';
import { renderToString } from 'react-dom/server';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { THEMES } from '../theme/theme';
import { Providers, useThemeChoice } from './Providers';

function Probe() {
  const { name, setName } = useThemeChoice();
  const theme = useTheme();
  return (
    <>
      <p>{name}</p>
      <p>{theme.colorSchemes.light.palette.primary.main}</p>
      <button onClick={() => setName(name === 'kachim' ? 'classic' : 'kachim')}>switch</button>
    </>
  );
}

afterEach(() => {
  vi.restoreAllMocks();
  window.localStorage.clear();
});

describe('Providers', () => {
  it('uses the Kachim colours by default', async () => {
    render(<Probe />, { wrapper: Providers });
    expect(await screen.findByText('kachim', { selector: 'p' })).toBeInTheDocument();
    expect(screen.getByText('#3d7344')).toBeInTheDocument();
  });

  it('saves a chosen theme and restores it', async () => {
    const user = userEvent.setup();
    const { unmount } = render(<Probe />, { wrapper: Providers });
    await user.click(screen.getByRole('button', { name: 'switch' }));
    expect(screen.getByText(THEMES.classic.theme.colorSchemes.light.palette.primary.main)).toBeInTheDocument();
    expect(window.localStorage.getItem('kachim.theme')).toBe('classic');
    unmount();

    render(<Probe />, { wrapper: Providers });
    expect(await screen.findByText('classic', { selector: 'p' })).toBeInTheDocument();

    // Another tab changing the choice reaches this one.
    window.localStorage.setItem('kachim.theme', 'kachim');
    act(() => window.dispatchEvent(new StorageEvent('storage', { key: 'kachim.theme' })));
    expect(await screen.findByText('kachim', { selector: 'p' })).toBeInTheDocument();
  });

  it('renders the default theme in the static HTML, whatever is saved', () => {
    window.localStorage.setItem('kachim.theme', 'classic');
    expect(renderToString(<Providers><Probe /></Providers>)).toContain('<p>kachim</p>');
  });

  it('ignores an unknown or prototype-chain saved theme', async () => {
    window.localStorage.setItem('kachim.theme', 'neon');
    const first = render(<Probe />, { wrapper: Providers });
    expect(await screen.findByText('kachim', { selector: 'p' })).toBeInTheDocument();
    first.unmount();

    window.localStorage.setItem('kachim.theme', 'toString');
    render(<Probe />, { wrapper: Providers });
    expect(await screen.findByText('kachim', { selector: 'p' })).toBeInTheDocument();
  });

  it('still switches when storage is blocked', async () => {
    const user = userEvent.setup();
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    render(<Probe />, { wrapper: Providers });
    const before = screen.getByText(/^(kachim|classic)$/, { selector: 'p' }).textContent;
    const after = before === 'kachim' ? 'classic' : 'kachim';
    await user.click(screen.getByRole('button', { name: 'switch' }));
    expect(screen.getByText(after, { selector: 'p' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'switch' }));
    expect(screen.getByText(before, { selector: 'p' })).toBeInTheDocument();
  });
});
