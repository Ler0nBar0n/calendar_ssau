import type { ActiveTab } from '../types';

interface SidebarProps {
  activeTab: ActiveTab;
  setActiveTab: (tab: ActiveTab) => void;
  role: 'student' | 'admin';
}

export function Sidebar({ activeTab, setActiveTab, role }: SidebarProps) {
  const allSidebarItems = [
    { id: 'calendar' as ActiveTab, label: 'Календарь мероприятий', iconDefault: '/Group%2022.svg', iconActive: '/Group%2023.svg', roles: ['student', 'admin'] },
    { id: 'afisha' as ActiveTab, label: 'Хроника', iconDefault: '/Group%2027.svg', iconActive: '/Group%2028.svg', roles: ['student', 'admin'] },
    { id: 'documents' as ActiveTab, label: 'Документы и PDF', iconDefault: '/Group%2044.svg', iconActive: '/Group%2043.svg', roles: ['student', 'admin'] },
    { id: 'personal' as ActiveTab, label: 'Личная занятость', iconDefault: '/Group%2033.svg', iconActive: '/Group%2034.svg', roles: ['student', 'admin'] },
    { id: 'admin' as ActiveTab, label: 'Админ-панель', iconDefault: '/Group%2031.svg', iconActive: '/Group%2032.svg', roles: ['admin'] },
  ];

  const sidebarItems = allSidebarItems.filter((item) => item.roles.includes(role));

  return (
    <aside
      className="fixed bottom-2 left-2 right-2 h-16 z-40 rounded-[20px] border border-[#999999] bg-white flex flex-row items-center justify-between px-3 py-1 overflow-x-auto overflow-y-hidden md:bottom-auto md:top-4 md:left-4 md:right-auto md:w-[100px] md:h-[calc(100vh-2rem)] lg:left-5 lg:top-5 lg:h-[calc(100vh-2.5rem)] md:rounded-[25px] md:flex-col md:px-3 md:py-4 md:overflow-y-auto md:overflow-x-hidden"
      style={{ boxShadow: '0px 0px 10px #999999' }}
    >
      <div className="flex flex-row md:flex-col items-center gap-1.5 sm:gap-2.5 md:gap-4">
        <button
          onClick={() => setActiveTab('calendar')}
          title="Календарь студенческих мероприятий"
          className="w-10 h-10 md:w-[70px] md:h-[70px] rounded-[14px] md:rounded-[18px] flex items-center justify-center shrink-0 transition cursor-pointer"
        >
          <img
            src="/logo.svg"
            alt="Логотип"
            className="w-10 h-10 md:w-[70px] md:h-[70px] object-contain"
            onError={(e) => { (e.currentTarget as HTMLImageElement).style.display = 'none'; }}
          />
        </button>

        {sidebarItems.map((item) => {
          const isActive = activeTab === item.id;
          return (
            <button
              key={item.id}
              onClick={() => setActiveTab(item.id)}
              title={item.label}
              className="group relative w-10 h-10 md:w-[70px] md:h-[70px] shrink-0 flex items-center justify-center transition-transform cursor-pointer"
              style={{ transform: isActive ? 'scale(1.06)' : 'scale(1)' }}
            >
              <img
                src={isActive ? item.iconActive : item.iconDefault}
                alt={item.label}
                className="w-10 h-10 md:w-[70px] md:h-[70px] object-contain"
              />
              <span className="hidden md:block pointer-events-none opacity-0 group-hover:opacity-100 transition-opacity absolute left-[82px] z-30 whitespace-nowrap bg-[#1E293B] text-white text-sm font-medium px-3 py-1.5 rounded-xl shadow-lg max-w-[min(80vw,320px)] break-words">
                {item.label}
              </span>
            </button>
          );
        })}
      </div>

      <button
        onClick={() => setActiveTab('profile')}
        title="Профиль"
        className="group relative w-10 h-10 md:w-[70px] md:h-[70px] shrink-0 flex items-center justify-center transition-transform cursor-pointer"
        style={{ transform: activeTab === 'profile' ? 'scale(1.06)' : 'scale(1)' }}
      >
        <img
          src={activeTab === 'profile' ? '/Group%2026.svg' : '/Group%2025.svg'}
          alt="Профиль"
          className="w-10 h-10 md:w-[70px] md:h-[70px] object-contain"
        />
        <span className="hidden md:block pointer-events-none opacity-0 group-hover:opacity-100 transition-opacity absolute left-[82px] z-30 whitespace-nowrap bg-[#1E293B] text-white text-sm font-medium px-3 py-1.5 rounded-xl shadow-lg max-w-[min(80vw,320px)] break-words">
          Профиль
        </span>
      </button>
    </aside>
  );
}