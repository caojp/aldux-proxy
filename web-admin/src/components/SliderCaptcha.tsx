import React, { useState, useRef, useEffect, useCallback } from 'react';
import { captchaAPI } from '@/api/client';
import type { SliderCaptcha as SliderCaptchaType } from '@/types';

interface SliderCaptchaProps {
  onSuccess: (captchaId: string, sliderX: number, token: string) => void;
  onFail?: () => void;
  onRefresh?: () => void;
}

/**
 * 滑块验证（弹窗模式）：与桌面客户端登录体验一致——
 * 点击触发按钮 → 弹出验证弹窗 → 在弹窗内向右滑动完成验证。
 */
export default function SliderCaptcha({ onSuccess, onFail, onRefresh }: SliderCaptchaProps) {
  const [captcha, setCaptcha] = useState<SliderCaptchaType | null>(null);
  const [loading, setLoading] = useState(true);
  const [isDragging, setIsDragging] = useState(false);
  const [sliderLeft, setSliderLeft] = useState(0);
  const [isVerified, setIsVerified] = useState(false);
  const [verifyStatus, setVerifyStatus] = useState<'idle' | 'success' | 'fail'>('idle');
  const [showModal, setShowModal] = useState(false);

  const startXRef = useRef(0);
  const startLeftRef = useRef(0);

  const containerWidth = 320;
  const sliderWidth = 50;  // 拼图块宽度
  const sliderButtonWidth = 50;  // 滑块按钮宽度
  const maxLeft = containerWidth - sliderButtonWidth;

  const loadCaptcha = useCallback(async () => {
    setLoading(true);
    setIsVerified(false);
    setVerifyStatus('idle');
    setSliderLeft(0);

    try {
      const res = await captchaAPI.getSlider();
      if (res.success && res.data) {
        setCaptcha(res.data);
      }
    } catch (error) {
      console.error('Failed to load captcha:', error);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadCaptcha();
  }, [loadCaptcha]);

  const openModal = () => {
    setShowModal(true);
    setVerifyStatus('idle');
  };

  const closeModal = () => {
    setShowModal(false);
  };

  const handleMouseDown = (e: React.MouseEvent) => {
    if (isVerified || loading) return;

    e.preventDefault();
    setIsDragging(true);
    startXRef.current = e.clientX;
    startLeftRef.current = sliderLeft;
  };

  const handleMouseMove = useCallback((e: MouseEvent) => {
    if (!isDragging || isVerified) return;

    const deltaX = e.clientX - startXRef.current;
    let newLeft = startLeftRef.current + deltaX;

    newLeft = Math.max(0, Math.min(newLeft, maxLeft));
    setSliderLeft(newLeft);
  }, [isDragging, isVerified, maxLeft]);

  const handleMouseUp = useCallback(async () => {
    if (!isDragging || isVerified || !captcha) return;

    setIsDragging(false);

    if (sliderLeft < 10) {
      setSliderLeft(0);
      return;
    }

    try {
      // 将滑块按钮的位置转换为背景图中拼图块的位置
      // 滑块按钮中心 = sliderLeft + sliderButtonWidth/2
      // 拼图块中心 = 拼图块 X + sliderWidth/2
      // 对齐时: sliderLeft + sliderButtonWidth/2 = 拼图块 X + sliderWidth/2
      // 拼图块 X = sliderLeft + (sliderButtonWidth - sliderWidth) / 2
      const offset = (sliderButtonWidth - sliderWidth) / 2;
      const actualSliderX = Math.round(sliderLeft + offset);

      const res = await captchaAPI.verifySlider({
        captcha_id: captcha.captcha_id,
        slider_x: actualSliderX,
      });

      if (res.success) {
        setIsVerified(true);
        setVerifyStatus('success');
        // 验证成功：关闭弹窗并把验证凭证传给父组件
        setShowModal(false);
        const token = res.data?.token || res.data?.verified_token || '';
        onSuccess(captcha.captcha_id, actualSliderX, token);
      } else {
        setVerifyStatus('fail');
        onFail?.();
        setTimeout(() => {
          loadCaptcha();
          onRefresh?.();
        }, 1000);
      }
    } catch {
      setVerifyStatus('fail');
      onFail?.();
      setTimeout(() => {
        loadCaptcha();
        onRefresh?.();
      }, 1000);
    }
  }, [isDragging, isVerified, captcha, sliderLeft, loadCaptcha, onSuccess, onFail, onRefresh]);

  useEffect(() => {
    if (isDragging) {
      document.addEventListener('mousemove', handleMouseMove);
      document.addEventListener('mouseup', handleMouseUp);
    }
    return () => {
      document.removeEventListener('mousemove', handleMouseMove);
      document.removeEventListener('mouseup', handleMouseUp);
    };
  }, [isDragging, handleMouseMove, handleMouseUp]);

  const handleRefresh = (e: React.MouseEvent) => {
    e.preventDefault();
    loadCaptcha();
    onRefresh?.();
  };

  // 触发按钮：点击后弹出验证弹窗（与桌面客户端交互一致）
  const renderTrigger = () => (
    <button
      type="button"
      onClick={openModal}
      disabled={isVerified && verifyStatus === 'success'}
      className={`w-full py-3 rounded-lg border transition-all duration-200 flex items-center justify-center gap-2 ${
        isVerified && verifyStatus === 'success'
          ? 'bg-green-500/15 border-green-500/40 text-green-400 cursor-default'
          : 'bg-dark-900 border-dark-700 text-dark-200 hover:border-primary-500/60 hover:text-primary-300 cursor-pointer'
      }`}
    >
      {isVerified && verifyStatus === 'success' ? (
        <>
          <span className="text-green-400 font-semibold">✓</span>
          <span className="text-sm font-medium">验证成功</span>
        </>
      ) : (
        <>
          <svg className="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <path d="M15 3h4a2 2 0 0 1 2 2v4" />
            <path d="M9 21H5a2 2 0 0 1-2-2v-4" />
            <path d="M12 8v4" />
            <path d="M12 16h.01" />
          </svg>
          <span className="text-sm">点击滑块验证</span>
        </>
      )}
    </button>
  );

  return (
    <>
      {renderTrigger()}

      {showModal && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 backdrop-blur-sm"
          onClick={closeModal}
        >
          <div
            className="bg-dark-800 border border-dark-700 rounded-2xl p-6 shadow-2xl"
            style={{ width: 360 }}
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between mb-4">
              <div className="flex items-center gap-2">
                <div className="w-7 h-7 rounded-lg bg-primary-500/15 flex items-center justify-center text-primary-400">
                  <svg className="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                    <path d="M12 2l8 4v6c0 5-3.5 8.5-8 10-4.5-1.5-8-5-8-10V6l8-4z" />
                  </svg>
                </div>
                <h3 className="text-sm font-semibold text-white">安全验证</h3>
              </div>
              <button
                type="button"
                onClick={closeModal}
                className="w-7 h-7 rounded-lg flex items-center justify-center text-dark-400 hover:text-white hover:bg-dark-700 transition-colors"
              >
                <svg className="w-4 h-4" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M18 6L6 18M6 6l12 12" />
                </svg>
              </button>
            </div>

            <p className="text-xs text-dark-400 mb-4">请将滑块拖动至缺口位置，完成验证</p>

            {loading ? (
              <div className="flex items-center justify-center" style={{ width: containerWidth, height: 220, background: '#f5f5f5', borderRadius: 8 }}>
                <span style={{ color: '#999' }}>加载中...</span>
              </div>
            ) : (
              <>
                <div
                  className="captcha-image"
                  style={{
                    position: 'relative',
                    width: containerWidth,
                    height: 160,
                    borderRadius: 8,
                    overflow: 'hidden',
                    marginBottom: 14,
                    background: '#f5f5f5',
                  }}
                >
                  {captcha && (
                    <>
                      <img
                        src={captcha.background}
                        alt="captcha background"
                        style={{ width: '100%', height: '100%', display: 'block' }}
                      />
                      <div
                        style={{
                          position: 'absolute',
                          left: sliderLeft,
                          top: captcha.slider_y,
                          width: sliderWidth,
                          height: sliderWidth,
                          transition: isDragging ? 'none' : 'left 0.3s ease',
                          pointerEvents: 'none',
                        }}
                      >
                        <img
                          src={captcha.slider}
                          alt="slider"
                          style={{ width: '100%', height: '100%', display: 'block' }}
                        />
                      </div>
                    </>
                  )}

                  <button
                    type="button"
                    onClick={handleRefresh}
                    style={{
                      position: 'absolute',
                      top: 8,
                      right: 8,
                      width: 28,
                      height: 28,
                      borderRadius: '50%',
                      background: 'rgba(255, 255, 255, 0.9)',
                      border: 'none',
                      cursor: 'pointer',
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      fontSize: 16,
                    }}
                    title="刷新验证码"
                  >
                    🔄
                  </button>

                  {verifyStatus === 'success' && (
                    <div style={{
                      position: 'absolute',
                      inset: 0,
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      background: 'rgba(0, 0, 0, 0.5)',
                    }}>
                      <span style={{ color: '#52c41a', fontSize: 18, fontWeight: 'bold' }}>✓ 验证成功</span>
                    </div>
                  )}
                  {verifyStatus === 'fail' && (
                    <div style={{
                      position: 'absolute',
                      inset: 0,
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      background: 'rgba(0, 0, 0, 0.5)',
                    }}>
                      <span style={{ color: '#ff4d4f', fontSize: 18, fontWeight: 'bold' }}>✗ 验证失败</span>
                    </div>
                  )}
                </div>

                <div
                  className="slider-track"
                  style={{
                    position: 'relative',
                    width: containerWidth,
                    height: 44,
                    background: '#f5f5f5',
                    borderRadius: 22,
                    border: '1px solid #e8e8e8',
                    overflow: 'hidden',
                  }}
                >
                  <div
                    className="slider-progress"
                    style={{
                      position: 'absolute',
                      left: 0,
                      top: 0,
                      height: '100%',
                      width: sliderLeft + sliderWidth / 2,
                      background: isVerified ? '#52c41a' : '#1890ff',
                      transition: isDragging ? 'none' : 'all 0.3s ease',
                      borderRadius: 22,
                    }}
                  />

                  <div
                    className="slider-text"
                    style={{
                      position: 'absolute',
                      inset: 0,
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      color: isVerified ? '#fff' : '#999',
                      fontSize: 14,
                      userSelect: 'none',
                      pointerEvents: 'none',
                    }}
                  >
                    {isVerified ? '验证成功' : '向右滑动完成验证'}
                  </div>

                  <div
                    className="slider-button"
                    onMouseDown={handleMouseDown}
                    style={{
                      position: 'absolute',
                      left: sliderLeft,
                      top: 2,
                      width: 40,
                      height: 38,
                      background: isVerified ? '#52c41a' : '#fff',
                      border: `2px solid ${isVerified ? '#52c41a' : '#1890ff'}`,
                      borderRadius: 19,
                      cursor: isVerified ? 'default' : 'grab',
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      transition: isDragging ? 'none' : 'left 0.3s ease',
                      boxShadow: '0 2px 8px rgba(0, 0, 0, 0.15)',
                    }}
                  >
                    <span style={{ fontSize: 18, color: isVerified ? '#fff' : '#1890ff' }}>
                      {isVerified ? '✓' : '→'}
                    </span>
                  </div>
                </div>
              </>
            )}
          </div>
        </div>
      )}
    </>
  );
}
