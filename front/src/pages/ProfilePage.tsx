import type { BackendUser } from '../api';

interface ProfilePageProps {
  user: BackendUser;
  onLogout: () => void;
}

const ROLE_NAMES: Record<BackendUser['role'], string> = {
  student: 'Студент',
  organizer: 'Организатор мероприятий',
  admin: 'Администратор системы',
};

export function ProfilePage({ user, onLogout }: ProfilePageProps) {
  return (
    <section className="rounded-[25px] border border-[#999999] bg-white p-4 sm:p-8 flex-1 min-w-0" style={{ boxShadow: '0px 0px 10px #999999' }}>
      <h1 className="text-2xl sm:text-3xl font-bold text-black mb-4 break-words">Профиль пользователя</h1>
      <div className="p-6 rounded-[20px] bg-blue-50/40 border border-[#0A75EA] max-w-xl mb-6">
        <p className="text-xl font-bold break-words">{user.full_name}</p>
        <p className="text-gray-600 mt-1">Email: {user.email}</p>
        {user.group_name && <p className="text-gray-600">Группа: {user.group_name}</p>}
        <p className="text-gray-600">Роль: {ROLE_NAMES[user.role]}</p>
      </div>
      <button
        onClick={onLogout}
        className="px-6 py-3 rounded-xl bg-red-600 text-white font-bold hover:bg-red-700 transition cursor-pointer"
      >
        Выйти из аккаунта
      </button>
    </section>
  );
}