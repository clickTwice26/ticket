'use client';

import Avatar from '@mui/material/Avatar';
import Box from '@mui/material/Box';
import Divider from '@mui/material/Divider';
import IconButton from '@mui/material/IconButton';
import ListItemIcon from '@mui/material/ListItemIcon';
import ListItemText from '@mui/material/ListItemText';
import ListSubheader from '@mui/material/ListSubheader';
import Menu from '@mui/material/Menu';
import MenuItem from '@mui/material/MenuItem';
import Tooltip from '@mui/material/Tooltip';
import Typography from '@mui/material/Typography';
import { useColorScheme } from '@mui/material/styles';
import { useState } from 'react';
import { THEMES } from '../theme/theme';
import { useThemeChoice } from './Providers';
import {
  Check as CheckIcon,
  DarkMode as DarkModeIcon,
  LightMode as LightModeIcon,
  Logout as LogoutIcon,
  Palette as PaletteIcon,
} from './icons';

/** "Staff One" → "SO", "Rahim" → "R", "" → "?". */
export function initials(name) {
  const parts = (name ?? '').trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return '?';
  return (parts[0][0] + (parts.length > 1 ? parts.at(-1)[0] : '')).toUpperCase();
}

/** The scheme on screen now: the saved choice, or the system's when that is 'system'. */
function useResolvedScheme() {
  const { mode, systemMode, setMode } = useColorScheme();
  // Both are undefined until mounted; that renders as light with nothing checked.
  const resolved = mode === 'system' ? systemMode : mode;
  return { resolved, setMode };
}

/** One-click switch between light and dark, shown next to the profile button. */
export function ThemeToggle() {
  const { resolved, setMode } = useResolvedScheme();
  const next = resolved === 'dark' ? 'light' : 'dark';
  const label = `Switch to ${next} mode`;
  return (
    <Tooltip title={label}>
      <IconButton aria-label={label} onClick={() => setMode(next)}>
        {resolved === 'dark' ? <LightModeIcon /> : <DarkModeIcon />}
      </IconButton>
    </Tooltip>
  );
}

/** The profile button: who is signed in, the colour theme, and sign out. Light/dark is the ThemeToggle beside it. */
export function ProfileMenu({ staff, onSignOut }) {
  const [anchor, setAnchor] = useState(null);
  const choice = useThemeChoice();
  const open = Boolean(anchor);
  const close = () => setAnchor(null);

  return (
    <>
      <Tooltip title="Profile">
        <IconButton
          aria-label="Profile"
          aria-haspopup="menu"
          aria-expanded={open}
          aria-controls={open ? 'profile-menu' : undefined}
          onClick={(e) => setAnchor(e.currentTarget)}
          sx={{ p: 0.5 }}
        >
          <Avatar sx={{ width: 34, height: 34, fontSize: 14, fontWeight: 700, bgcolor: 'primary.main', color: 'primary.contrastText' }}>
            {initials(staff.name)}
          </Avatar>
        </IconButton>
      </Tooltip>
      <Menu
        id="profile-menu"
        anchorEl={anchor}
        open={open}
        onClose={close}
        anchorOrigin={{ vertical: 'bottom', horizontal: 'right' }}
        transformOrigin={{ vertical: 'top', horizontal: 'right' }}
        slotProps={{ paper: { sx: { minWidth: 240, mt: 1 } } }}
      >
        <Box sx={{ px: 2, py: 1.5 }}>
          <Typography variant="body1" sx={{ fontWeight: 600 }} noWrap>
            {staff.name}
          </Typography>
          <Typography variant="body2" color="text.secondary" noWrap>
            {staff.email}
          </Typography>
          <Typography variant="caption" color="text.secondary" sx={{ textTransform: 'uppercase' }}>
            {staff.role}
          </Typography>
        </Box>
        <Divider />
        <ListSubheader sx={{ display: 'flex', alignItems: 'center', gap: 1, lineHeight: '36px', bgcolor: 'transparent' }}>
          <PaletteIcon size={16} /> Theme
        </ListSubheader>
        {Object.entries(THEMES).map(([key, { label, theme }]) => (
          <MenuItem
            key={key}
            selected={choice.name === key}
            onClick={() => choice.setName(key)}
            role="menuitemradio"
            aria-checked={choice.name === key}
          >
            <ListItemIcon>
              <Box sx={{ width: 20, height: 20, borderRadius: '50%', bgcolor: theme.colorSchemes.light.palette.primary.main, border: 2, borderColor: 'background.paper', boxShadow: 1 }} />
            </ListItemIcon>
            <ListItemText primary={label} />
            {choice.name === key && <CheckIcon size={18} />}
          </MenuItem>
        ))}
        <Divider />
        <MenuItem
          onClick={() => {
            close();
            onSignOut();
          }}
        >
          <ListItemIcon>
            <LogoutIcon />
          </ListItemIcon>
          <ListItemText primary="Sign out" />
        </MenuItem>
      </Menu>
    </>
  );
}
