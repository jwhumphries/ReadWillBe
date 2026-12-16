import {useState, useRef, useEffect} from 'react';
import {Bell} from 'lucide-react';
import {
  useNotificationCount,
  useNotificationReadings,
} from '../api/notifications';

export interface NotificationBellProps {
  initialCount?: number;
  pollInterval?: number;
}

export function NotificationBell({
  initialCount = 0,
  pollInterval = 60000,
}: NotificationBellProps) {
  const [isOpen, setIsOpen] = useState(false);
  const dropdownRef = useRef<HTMLDivElement>(null);

  const {data: countData} = useNotificationCount(initialCount, pollInterval);
  const {data: readingsData, isLoading, refetch} = useNotificationReadings();

  const count = countData.count;
  const readings = readingsData?.readings ?? [];

  // Handle click outside to close dropdown
  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (
        dropdownRef.current &&
        !dropdownRef.current.contains(event.target as Node)
      ) {
        setIsOpen(false);
      }
    };

    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

  const handleToggle = () => {
    const newIsOpen = !isOpen;
    setIsOpen(newIsOpen);
    if (newIsOpen) {
      void refetch();
    }
  };

  return (
    <div
      // daisyUI hides .dropdown-content unless the .dropdown is a <details>,
      // is hovered, holds focus, or carries dropdown-open. This dropdown is
      // driven by React state, so it must set the class explicitly rather than
      // depend on the trigger happening to keep focus.
      className={`dropdown dropdown-end${isOpen ? ' dropdown-open' : ''}`}
      ref={dropdownRef}
    >
      <button
        type="button"
        className="btn btn-ghost btn-circle"
        onClick={handleToggle}
        aria-label="Notifications"
      >
        <div className="indicator">
          <Bell className="h-5 w-5" />
          {count > 0 && (
            <span className="badge badge-sm badge-primary indicator-item">
              {count > 99 ? '99+' : count}
            </span>
          )}
        </div>
      </button>

      {isOpen && (
        <div className="dropdown-content menu bg-base-200 rounded-box z-50 w-80 p-2 shadow-lg mt-2">
          <div className="px-2 py-1 font-semibold border-b border-base-300 mb-2">
            Today's Readings
          </div>
          {isLoading ? (
            <div className="flex justify-center py-4">
              <span className="loading loading-spinner loading-sm"></span>
            </div>
          ) : readings.length === 0 ? (
            <div className="text-center py-4 text-base-content/60">
              No readings for today
            </div>
          ) : (
            <ul className="max-h-64 overflow-y-auto">
              {readings.map(reading => (
                <li key={reading.id}>
                  <a
                    href={
                      reading.plan ? `/plans/${reading.plan.id}` : '/dashboard'
                    }
                    className="flex flex-col items-start gap-1"
                  >
                    <span className="text-sm font-medium truncate w-full">
                      {reading.content}
                    </span>
                    {reading.plan && (
                      <span className="text-xs opacity-60">
                        {reading.plan.title}
                      </span>
                    )}
                  </a>
                </li>
              ))}
            </ul>
          )}
          <div className="border-t border-base-300 mt-2 pt-2">
            <a href="/dashboard" className="btn btn-ghost btn-sm w-full">
              View Dashboard
            </a>
          </div>
        </div>
      )}
    </div>
  );
}
