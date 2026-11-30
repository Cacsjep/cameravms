// The docs pages in reading order: the sidebar and the docs home list them from here.
export const docs = [
	{ slug: 'install', title: 'Install', sub: 'Put the app on a camera and open it.', icon: 'mdiDownload' },
	{ slug: 'live', title: 'Live view', sub: 'Pages, views, tile controls and PTZ.', icon: 'mdiViewGridOutline' },
	{ slug: 'archive', title: 'Playback and export', sub: 'Timeline, speed, jumps and export.', icon: 'mdiHistory' },
	{ slug: 'cameras', title: 'Cameras', sub: 'Add, edit, channels and storage.', icon: 'mdiCctv' },
	{ slug: 'rules', title: 'Recording rules', sub: 'When each camera records, and where.', icon: 'mdiRecordCircleOutline' },
	{ slug: 'views', title: 'Views', sub: 'Your own camera layouts.', icon: 'mdiViewDashboardOutline' },
	{ slug: 'settings', title: 'Settings', sub: 'Theme, picture fit, diagnostics, HTTPS.', icon: 'mdiTune' },
	{ slug: 'access', title: 'Accounts and security', sub: 'Who can see and change what.', icon: 'mdiShieldAccountOutline' },
	{ slug: 'troubleshooting', title: 'Troubleshooting', sub: 'What a message means and what to do.', icon: 'mdiLifebuoy' },
] as const;
