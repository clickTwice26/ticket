import { act, screen } from '@testing-library/react';
import { render } from '../test/render';
import userEvent from '@testing-library/user-event';
import { renderToString } from 'react-dom/server';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, api, onSignedOut, resetSessionCache } from '../lib/api';
import { me } from '../test/apiMock';
import { InviteAccept } from './InviteAccept';
import { initials } from './ProfileMenu';
import { SignIn } from './SignIn';
import { StaffShell } from './StaffShell';

vi.mock('../lib/api', async (importOriginal) => (await import('../test/apiMock')).apiMock(await importOriginal()));
vi.mock('next/navigation', async (importOriginal) => ({ ...(await importOriginal()), useRouter: () => ({ push: vi.fn() }), usePathname: () => '/orders' }));

beforeEach(() => {
  Object.values(api).forEach((f) => f.mockReset());
  resetSessionCache.mockReset();
});

describe('StaffShell', () => {
  it('shows the page and the navigation the role may use', async () => {
    api.me.mockResolvedValue(me('support'));
    render(<StaffShell roles={['support']}>{(m) => <p>Hello {m.staff.name}</p>}</StaffShell>);
    expect(screen.getByText('Loading…')).toBeInTheDocument();
    expect(await screen.findByText('Hello Staff One')).toBeInTheDocument();
    const links = screen.getAllByRole('link').map((a) => a.textContent);
    expect(links).toEqual(['Overview', 'Orders', 'Sell offline']);
  });

  it('refuses a page outside the role', async () => {
    api.me.mockResolvedValue(me('gate'));
    render(<StaffShell roles={['organizer']}>{() => <p>secret</p>}</StaffShell>);
    expect(await screen.findByRole('alert')).toHaveTextContent('Your role cannot use this page.');
    expect(screen.queryByText('secret')).not.toBeInTheDocument();
  });

  it('asks signed-out staff to sign in, and signs out', async () => {
    const user = userEvent.setup();
    api.me.mockRejectedValueOnce(new ApiError(401, 'signed_out', 'Please sign in.'));
    render(<StaffShell roles={['gate']}>{() => <p>in</p>}</StaffShell>);
    expect(await screen.findByRole('heading', { name: 'Staff sign-in' })).toBeInTheDocument();

    api.me.mockResolvedValue(me('gate'));
    api.logout.mockRejectedValue(new ApiError(0, 'network', 'x'));
    render(<StaffShell roles={['gate']}>{() => <p>in</p>}</StaffShell>);
    await user.click(await screen.findByRole('button', { name: 'Profile' }));
    await user.click(await screen.findByRole('menuitem', { name: 'Sign out' }));
    expect(screen.getAllByRole('heading', { name: 'Staff sign-in' })).toHaveLength(2);
    expect(resetSessionCache).toHaveBeenCalled();
  });

  it('switches theme from the toggle and the profile menu', async () => {
    const user = userEvent.setup();
    api.me.mockResolvedValue(me('gate'));
    render(<StaffShell roles={['gate']}>{() => <p>in</p>}</StaffShell>);
    await user.click(await screen.findByRole('button', { name: 'Switch to dark mode' }));
    expect(screen.getByRole('button', { name: 'Switch to light mode' })).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Profile' }));
    // Light/dark lives only on the toggle, not in the menu.
    expect(screen.queryByRole('menuitemradio', { name: 'Dark' })).not.toBeInTheDocument();

    // Colour theme: Kachim by default, Classic on request.
    expect(screen.getByRole('menuitemradio', { name: 'Kachim' })).toHaveAttribute('aria-checked', 'true');
    await user.click(screen.getByRole('menuitemradio', { name: 'Classic' }));
    expect(screen.getByRole('menuitemradio', { name: 'Classic' })).toHaveAttribute('aria-checked', 'true');
    await user.keyboard('{Escape}');
    await user.click(await screen.findByRole('button', { name: 'Switch to light mode' }));
    expect(screen.getByRole('button', { name: 'Switch to dark mode' })).toBeInTheDocument();
  });

  it('shows initials on the profile button', () => {
    expect(initials('Staff One')).toBe('SO');
    expect(initials(' rahim ')).toBe('R');
    expect(initials('Abdul Karim Khan')).toBe('AK');
  });

  it('reports an unreachable service', async () => {
    api.me.mockRejectedValue(new ApiError(0, 'network', 'x'));
    render(<StaffShell roles={['gate']}>{() => null}</StaffShell>);
    expect(await screen.findByRole('alert')).toHaveTextContent('Check the VPN');
  });

  it('returns to sign-in when a child request receives signed_out', async () => {
    let fire;
    const unsub = vi.fn();
    onSignedOut.mockImplementationOnce((fn) => {
      fire = fn;
      return unsub;
    });
    api.me.mockResolvedValue(me('support'));
    render(<StaffShell roles={['support']}>{(m) => <p>Hello {m.staff.name}</p>}</StaffShell>);
    expect(await screen.findByText('Hello Staff One')).toBeInTheDocument();
    act(() => fire());
    expect(screen.getByRole('heading', { name: 'Staff sign-in' })).toBeInTheDocument();
  });
});

describe('SignIn', () => {
  async function fill(user) {
    await user.type(screen.getByLabelText(/^Email/), 'org@example.org');
    await user.type(screen.getByLabelText(/^Password/), 'correct horse');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
  }

  it('signs in with email and password and re-enables if session reload keeps SignIn mounted', async () => {
    const user = userEvent.setup();
    const onSignedIn = vi.fn().mockResolvedValue(undefined);
    api.login.mockResolvedValue({ staff: {} });
    render(<SignIn onSignedIn={onSignedIn} />);
    await fill(user);
    expect(onSignedIn).toHaveBeenCalled();
    expect(api.login).toHaveBeenCalledWith('org@example.org', 'correct horse');
    expect(resetSessionCache).toHaveBeenCalled();
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeEnabled();
  });

  it('explains a failure', async () => {
    const user = userEvent.setup();
    api.login.mockRejectedValue(new ApiError(401, 'sign_in_failed', 'Those details did not match.'));
    render(<SignIn onSignedIn={vi.fn()} />);
    await fill(user);
    expect(await screen.findByRole('alert')).toHaveTextContent('Those details did not match.');
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeEnabled();
  });
});

describe('InviteAccept', () => {
  async function fill(user, a = 'a long password', b = a) {
    await user.type(screen.getByLabelText(/^New password/), a);
    await user.type(screen.getByLabelText(/^Repeat password/), b);
    await user.click(screen.getByRole('button', { name: 'Set password' }));
  }

  it('sets the password', async () => {
    const user = userEvent.setup();
    api.acceptInvite.mockResolvedValue({ staff: {} });
    render(<InviteAccept getToken={() => 'tok'} />);
    await fill(user);
    expect(await screen.findByRole('heading', { name: 'You are set up' })).toBeInTheDocument();
    expect(api.acceptInvite).toHaveBeenCalledWith('tok', 'a long password');
    expect(resetSessionCache).toHaveBeenCalled();
  });

  it('checks the passwords match', async () => {
    const user = userEvent.setup();
    render(<InviteAccept getToken={() => 'tok'} />);
    await fill(user, 'a long password', 'another one!!');
    expect(screen.getByRole('alert')).toHaveTextContent('do not match');
    expect(api.acceptInvite).not.toHaveBeenCalled();
  });

  it('explains a failure', async () => {
    const user = userEvent.setup();
    api.acceptInvite.mockRejectedValue(new ApiError(404, 'invite_invalid', 'This invitation is not valid.'));
    render(<InviteAccept getToken={() => 'tok'} />);
    await fill(user);
    expect(await screen.findByRole('alert')).toHaveTextContent('This invitation is not valid.');
    expect(screen.getByRole('button', { name: 'Set password' })).toBeEnabled();
  });

  it('reads the token from the link once and strips it', () => {
    window.history.pushState({}, '', '/invite/#secret-token');
    render(<InviteAccept />);
    expect(window.location.hash).toBe('');
    expect(screen.getByRole('button', { name: 'Set password' })).toBeInTheDocument();
  });

  it('needs the full link, and renders empty on the server', () => {
    render(<InviteAccept getToken={() => ''} />);
    expect(screen.getByRole('alert')).toHaveTextContent('Open the full invitation link');
    expect(renderToString(<InviteAccept getToken={() => 'tok'} />)).toContain('aria-busy="true"');
  });
});

describe('InviteAccept without a token in the link', () => {
  it('asks for the full link', async () => {
    vi.resetModules();
    window.history.pushState({}, '', '/invite/');
    const { InviteAccept: Fresh } = await import('./InviteAccept');
    render(<Fresh />);
    expect(screen.getByRole('alert')).toHaveTextContent('Open the full invitation link');
  });
});
